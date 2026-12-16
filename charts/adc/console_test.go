package chart

import (
	"slices"
	"testing"

	"sigs.k8s.io/yaml"
)

func find(objs []object, kind, name string) object {
	for _, o := range objs {
		if o.kind() == kind && str(o, "metadata", "name") == name {
			return o
		}
	}
	return nil
}

func mustFind(t *testing.T, objs []object, kind, name string) object {
	t.Helper()
	o := find(objs, kind, name)
	if o == nil {
		t.Fatalf("%s %s not rendered", kind, name)
	}
	return o
}

func list(v any) []any { l, _ := v.([]any); return l }

// consoleConfig decodes ConfigMap adc-config key values.yaml.
func consoleConfig(t *testing.T, objs []object) map[string]any {
	t.Helper()
	var cfg map[string]any
	if err := yaml.Unmarshal([]byte(str(mustFind(t, objs, "ConfigMap", "adc-config"), "data", "values.yaml")), &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func podAnnotation(t *testing.T, objs []object, key string) string {
	t.Helper()
	return str(mustFind(t, objs, "Deployment", "adc-console"), "spec", "template", "metadata", "annotations", key)
}

// IT-HELM-08 (console part), docs/04 §7.5: the console objects live in the
// release namespace; its only permission is Secrets there; no ClusterRole,
// no Namespace.
func TestConsoleObjects(t *testing.T) {
	objs := wantOK(t)
	for _, n := range []struct{ kind, name string }{
		{"ServiceAccount", "adc-console"}, {"Role", "adc-console"}, {"RoleBinding", "adc-console"},
		{"Service", "adc-console"}, {"Deployment", "adc-console"}, {"ConfigMap", "adc-config"}, {"ConfigMap", "adc-admins"},
	} {
		if ns := str(mustFind(t, objs, n.kind, n.name), "metadata", "namespace"); ns != "adc-system" {
			t.Errorf("%s %s in namespace %q, want adc-system", n.kind, n.name, ns)
		}
	}
	for _, o := range objs {
		if k := o.kind(); k == "ClusterRole" || k == "ClusterRoleBinding" || (k == "Namespace" && str(o, "metadata", "name") != "adc-runtime") {
			t.Errorf("%s %s rendered", k, str(o, "metadata", "name"))
		}
	}
	rules := list(get(mustFind(t, objs, "Role", "adc-console"), "rules"))
	if len(rules) != 1 {
		t.Fatalf("Role adc-console has %d rules, want 1", len(rules))
	}
	r := rules[0].(map[string]any)
	if !slices.Equal(list(r["resources"]), []any{"secrets"}) || !slices.Equal(list(r["verbs"]), []any{"get", "create", "update", "delete"}) {
		t.Errorf("Role adc-console rule = %v, want secrets get/create/update/delete", r)
	}
	d := mustFind(t, objs, "Deployment", "adc-console")
	if sa := str(d, "spec", "template", "spec", "serviceAccountName"); sa != "adc-console" {
		t.Errorf("serviceAccountName %q", sa)
	}
	c := list(get(d, "spec", "template", "spec", "containers"))[0].(map[string]any)
	if img := str(c, "image"); img != "adc-console:dev" {
		t.Errorf("image %q", img)
	}
	if !slices.Contains(list(c["args"]), any("--config=/etc/adc/config/values.yaml")) {
		t.Errorf("args %v", c["args"])
	}
	objs = wantOK(t, nest("global.imageRegistry", "10.96.200.10:5000"), nest("console.image.tag", "v1"))
	c = list(get(mustFind(t, objs, "Deployment", "adc-console"), "spec", "template", "spec", "containers"))[0].(map[string]any)
	if img := str(c, "image"); img != "10.96.200.10:5000/adc-console:v1" {
		t.Errorf("image %q", img)
	}
}

// IT-HELM-18: adc-config holds models and defaults and is mounted in the
// console; the pod-template checksum changes with either.
func TestConfigDelivery(t *testing.T) {
	objs := wantOK(t)
	cfg := consoleConfig(t, objs)
	for _, k := range []string{"models", "defaults", "namespaces", "gitops", "auth", "runtime", "inbound", "mounts"} {
		if _, ok := cfg[k]; !ok {
			t.Errorf("adc-config values.yaml lacks %s", k)
		}
	}
	if ns := str(cfg, "consoleNamespace"); ns != "adc-system" {
		t.Errorf("consoleNamespace %q", ns)
	}
	if n := str(cfg, "runtime", "egressGateway", "name"); n != "adc-egress" {
		t.Errorf("egress name %q", n)
	}
	if get(cfg, "gitops", "credential") != nil || get(cfg, "auth", "oidc", "clientSecret") != nil {
		t.Error("adc-config carries secret references it does not need")
	}
	vols := list(get(mustFind(t, objs, "Deployment", "adc-console"), "spec", "template", "spec", "volumes"))
	var mounted []string
	for _, v := range vols {
		if n := str(v, "configMap", "name"); n != "" {
			mounted = append(mounted, n)
		}
	}
	if !slices.Equal(mounted, []string{"adc-config", "adc-admins"}) {
		t.Errorf("mounted ConfigMaps %v", mounted)
	}
	base := podAnnotation(t, objs, "adc.dev/config-checksum")
	for _, o := range []string{
		nest("models", map[string]any{"providers": map[string]any{"anthropic": map[string]any{"models": []string{"m"}}}}),
		nest("defaults", map[string]any{"worker": map[string]any{"permissions": map[string]any{"adminEdit": true}}}),
	} {
		if got := podAnnotation(t, wantOK(t, o), "adc.dev/config-checksum"); got == base {
			t.Errorf("checksum unchanged by %s", o)
		}
	}
}

// IT-HELM-21 (render part), adc-w0t C-3: ConfigMap adc-admins key subjects,
// one subject per line, mounted; a change restarts the console.
func TestAdminSubjects(t *testing.T) {
	objs := wantOK(t, nest("auth.adminSubjects", []string{"sub-1", "sub-2"}))
	if s := str(mustFind(t, objs, "ConfigMap", "adc-admins"), "data", "subjects"); s != "sub-1\nsub-2\n" {
		t.Errorf("subjects %q", s)
	}
	empty := wantOK(t, nest("auth.adminSubjects", []string{}))
	if s := str(mustFind(t, empty, "ConfigMap", "adc-admins"), "data", "subjects"); s != "" {
		t.Errorf("empty subjects %q", s)
	}
	if podAnnotation(t, objs, "adc.dev/admins-checksum") == podAnnotation(t, empty, "adc.dev/admins-checksum") {
		t.Error("admins checksum unchanged")
	}
	cfg := consoleConfig(t, objs)
	if p := str(cfg, "mounts", "adminSubjects"); p != "/etc/adc/admins/subjects" {
		t.Errorf("mounts.adminSubjects %q", p)
	}
	if g := str(cfg, "auth", "adminGroup"); g != "adc-admins" {
		t.Errorf("auth.adminGroup %q", g)
	}
	wantErr(t, "auth.oidc", nest("auth.oidc.issuerURL", nil))
}

// docs/04 §9.1 gitops.argocd: AppProject + Application syncing console/ into
// both namespaces; repository Secret and console secrets from ExternalSecrets.
func TestArgoApplication(t *testing.T) {
	objs := wantOK(t)
	p := mustFind(t, objs, "AppProject", "adc")
	var dests []string
	for _, d := range list(get(p, "spec", "destinations")) {
		dests = append(dests, str(d, "namespace"))
	}
	if !slices.Equal(dests, []string{"adc-system", "adc-runtime"}) {
		t.Errorf("destinations %v", dests)
	}
	if len(list(get(p, "spec", "clusterResourceWhitelist"))) != 0 {
		t.Error("cluster-scoped resources allowed")
	}
	a := mustFind(t, objs, "Application", "adc-objects")
	if str(a, "metadata", "namespace") != "argocd" || str(a, "spec", "source", "repoURL") != "https://github.com/lago-morph/adc-gitops-mvp.git" ||
		str(a, "spec", "source", "path") != "console" || str(a, "spec", "source", "targetRevision") != "main" ||
		get(a, "spec", "source", "directory", "recurse") != true || get(a, "spec", "syncPolicy", "automated", "prune") != true {
		t.Errorf("Application %v", a["spec"])
	}
	repo := mustFind(t, objs, "ExternalSecret", "adc-gitops-repo")
	if str(repo, "metadata", "namespace") != "argocd" ||
		str(repo, "spec", "target", "template", "metadata", "labels", "argocd.argoproj.io/secret-type") != "repository" ||
		str(repo, "spec", "target", "template", "data", "password") != "{{ .token }}" {
		t.Errorf("repository ExternalSecret %v", repo["spec"])
	}
	for name, prop := range map[string]string{"adc-gitops-token": "token", "adc-oidc-client-secret": "clientSecret"} {
		es := mustFind(t, objs, "ExternalSecret", name)
		d := list(get(es, "spec", "data"))[0]
		if str(es, "metadata", "namespace") != "adc-system" || str(d, "secretKey") != prop || str(d, "remoteRef", "property") != prop ||
			str(es, "spec", "secretStoreRef", "name") != "platform-store" {
			t.Errorf("ExternalSecret %s %v", name, es["spec"])
		}
	}
	objs = wantOK(t, nest("gitops.argocd", map[string]any{"createProject": false, "createApplication": false, "repoCredentialSecret": map[string]any{"create": false}}))
	if find(objs, "AppProject", "adc") != nil || find(objs, "Application", "adc-objects") != nil || find(objs, "ExternalSecret", "adc-gitops-repo") != nil {
		t.Error("ArgoCD objects rendered although disabled")
	}
}

// secrets.storeRef.create: the Kubernetes-backed store writes Secrets of the
// release namespace only and serves only the release and the runtime
// namespace (its conditions).
func TestSecretStore(t *testing.T) {
	if find(wantOK(t), "ClusterSecretStore", "adc-store") != nil {
		t.Fatal("store rendered with create: false")
	}
	objs := wantOK(t, nest("secrets.storeRef", map[string]any{"name": "adc-store", "create": true}))
	s := mustFind(t, objs, "ClusterSecretStore", "adc-store")
	if str(s, "spec", "provider", "kubernetes", "remoteNamespace") != "adc-system" ||
		str(s, "spec", "provider", "kubernetes", "auth", "serviceAccount", "name") != "adc-store" {
		t.Errorf("store %v", s["spec"])
	}
	// Only the namespaces of the Credential ExternalSecrets may use it.
	if c := list(get(s, "spec", "conditions")); len(c) != 1 ||
		!slices.Equal(list(get(c[0], "namespaces")), []any{"adc-system", "adc-runtime"}) {
		t.Errorf("store conditions %v", get(s, "spec", "conditions"))
	}
	r := mustFind(t, objs, "Role", "adc-store")
	rules := list(r["rules"])
	if str(r, "metadata", "namespace") != "adc-system" || len(rules) != 1 || !slices.Equal(list(get(rules[0], "resources")), []any{"secrets"}) {
		t.Errorf("Role adc-store %v", r)
	}
	// A chart-created store must be cluster-wide: a namespaced one would be
	// missing in the runtime namespace (Model ExternalSecrets).
	wantErr(t, "secrets.storeRef.kind", nest("secrets.storeRef", map[string]any{"kind": "SecretStore", "name": "s", "create": true}))
	// A platform SecretStore (create: false) stays allowed.
	wantOK(t, nest("secrets.storeRef", map[string]any{"kind": "SecretStore", "name": "s", "create": false}))
}

// secrets.remoteKeyPrefix holds the whole key path; the default gives the
// same keys as before the change, adc/credentials/<id> (adc-eye.10).
func TestRemoteKeyPrefix(t *testing.T) {
	for want, overrides := range map[string][]string{
		"adc/credentials/": nil,
		"adc-credentials-": {nest("secrets.remoteKeyPrefix", "adc-credentials-")},
	} {
		if got := str(consoleConfig(t, wantOK(t, overrides...)), "secrets", "remoteKeyPrefix"); got != want {
			t.Errorf("remoteKeyPrefix = %q, want %q", got, want)
		}
	}
}
