// Package chart holds the render tests of the adc chart (docs/04 §3.16, §9.1;
// docs/07 IT-HELM rows; docs/10 §6.1 C9 row). They run helm from PATH and are
// skipped where helm is not installed; `make chart-test` provides it.
package chart

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"
)

const mvpValues = "ci/values-mvp.yaml"

// object is one rendered manifest.
type object map[string]any

func (o object) kind() string { return str(o, "kind") }

// str returns the string at path, or "".
func str(v any, path ...string) string {
	s, _ := get(v, path...).(string)
	return s
}

// get walks maps along path.
func get(v any, path ...string) any {
	if o, ok := v.(object); ok {
		v = map[string]any(o)
	}
	for _, p := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[p]
	}
	return v
}

// render runs helm template in the release namespace adc-system with the MVP
// values, then the given override documents (YAML), and returns the objects or
// helm's error output.
func render(t *testing.T, overrides ...string) ([]object, string) {
	t.Helper()
	bin, err := exec.LookPath("helm")
	if err != nil {
		t.Skip("helm not installed")
	}
	args := []string{"template", "t", ".", "-n", "default", "-f", mvpValues}
	dir := t.TempDir()
	for i, o := range overrides {
		p := filepath.Join(dir, "o"+string(rune('a'+i))+".yaml")
		if err := os.WriteFile(p, []byte(o), 0o600); err != nil {
			t.Fatal(err)
		}
		args = append(args, "-f", p)
	}
	cmd := exec.Command(bin, args...)
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		if stderr.Len() == 0 {
			t.Fatalf("helm template: %v", err)
		}
		return nil, stderr.String()
	}
	var objs []object
	for _, doc := range strings.Split(out.String(), "\n---\n") {
		var o object
		if err := yaml.Unmarshal([]byte(doc), &o); err != nil {
			t.Fatal(err)
		}
		if o.kind() != "" {
			objs = append(objs, o)
		}
	}
	return objs, ""
}

// nest turns "a.b.c" = v into {a: {b: {c: v}}} as YAML.
func nest(path string, v any) string {
	m := map[string]any{}
	set(m, path, v)
	b, _ := yaml.Marshal(m)
	return string(b)
}

func set(m map[string]any, path string, v any) {
	parts := strings.Split(path, ".")
	for _, p := range parts[:len(parts)-1] {
		next, ok := m[p].(map[string]any)
		if !ok {
			next = map[string]any{}
			m[p] = next
		}
		m = next
	}
	m[parts[len(parts)-1]] = v
}

func wantOK(t *testing.T, overrides ...string) []object {
	t.Helper()
	objs, errOut := render(t, overrides...)
	if errOut != "" {
		t.Fatalf("render failed:\n%s", errOut)
	}
	return objs
}

func wantErr(t *testing.T, want string, overrides ...string) {
	t.Helper()
	_, errOut := render(t, overrides...)
	if errOut == "" {
		t.Fatalf("render succeeded, want an error naming %q (overrides %q)", want, overrides)
	}
	if !strings.Contains(errOut, want) {
		t.Fatalf("error does not name %q:\n%s", want, errOut)
	}
}

func TestMVPValues(t *testing.T) {
	wantOK(t)
}

// IT-HELM-01 (schema part), IT-HELM-21 (OIDC part), IT-HELM-22: a required
// key left empty or removed fails naming the key.
func TestRequiredKeys(t *testing.T) {
	for _, key := range []string{
		"namespaces.runtime",
		"runtime.kagent.harness.image",
		"auth.oidc.issuerURL",
		"auth.oidc.clientID",
		"gitops.repoUrl",
		"endpoints.external.url",
	} {
		t.Run(key, func(t *testing.T) {
			wantErr(t, key, nest(key, ""))
			// null removes the key from the merged values.
			parent, leaf := key[:strings.LastIndex(key, ".")], key[strings.LastIndex(key, ".")+1:]
			wantErr(t, parent+": "+leaf+" is required", nest(key, nil))
		})
	}
}

// IT-HELM-03 (schema part): a path and a trailing slash are accepted; a query,
// a fragment and another scheme are rejected naming the key.
func TestBaseURLForms(t *testing.T) {
	for _, ok := range []string{"https://adc-api.shareplay.com/int", "https://adc-api.shareplay.com/"} {
		t.Run("ok "+ok, func(t *testing.T) {
			wantOK(t, nest("inbound.external", map[string]any{"baseUrl": ok, "ingress": map[string]any{"create": false}}))
		})
	}
	// "" = the side has no URLs (then no proxy instance serves it).
	internalOnly := proxyInstances(map[string]any{"name": "adc-inbound", "sides": []string{"internal"}, "ports": map[string]any{"internal": 8080, "ops": 9090}})
	wantOK(t, nest("inbound.external", map[string]any{"baseUrl": "", "ingress": map[string]any{"create": false}}), internalOnly)
	for _, bad := range []string{"https://adc-api.shareplay.com/?a=b", "https://adc-api.shareplay.com/#x", "ftp://adc-api.shareplay.com", "adc-api.shareplay.com"} {
		t.Run("bad "+bad, func(t *testing.T) {
			wantErr(t, "inbound.external.baseUrl", nest("inbound.external.baseUrl", bad))
		})
	}
}

// IT-HELM-02 (schema part): a side ingress needs a hostname equal to the host
// of the side's baseUrl; a side without ingress renders.
func TestSideIngressConsistency(t *testing.T) {
	wantErr(t, "inbound.external.ingress.hostname", nest("inbound.external.ingress.hostname", ""))
	wantErr(t, "inbound.external.ingress.hostname", nest("inbound.external.ingress.hostname", "other.shareplay.com"))
	wantErr(t, "inbound.internal.baseUrl", nest("inbound.internal.baseUrl", ""))
	wantErr(t, "inbound.internal.ingress: gateway is required", nest("inbound.internal.ingress.gateway", nil))
	wantOK(t, nest("inbound.internal", map[string]any{"baseUrl": "", "ingress": nil}), externalOnly)
}

// IT-HELM-05 (lint part): a tag-only harness image is an error in mvp and
// renders in dev (the install notes carry the warning; helm template does not
// render notes); authMode insecure is refused in mvp (docs/04 §9.3).
func TestHarnessDigest(t *testing.T) {
	tagOnly := nest("runtime.kagent.harness.image", "10.96.200.10:5000/adc-harness:v1")
	wantErr(t, "runtime.kagent.harness.image: must be digest-pinned", tagOnly)
	wantErr(t, "runtime.kagent.authMode: insecure is refused", nest("runtime.kagent.authMode", "insecure"))
	dev := nest("global.environment", "dev")
	wantOK(t, dev, tagOnly)
	wantOK(t, dev, nest("runtime.kagent.authMode", "insecure"))
}

// withdrawnTable reads templates/_withdrawn.tpl.
func withdrawnTable(t *testing.T) map[string]string {
	t.Helper()
	b, err := os.ReadFile("templates/_withdrawn.tpl")
	if err != nil {
		t.Fatal(err)
	}
	body := regexp.MustCompile(`(?s)define "adc.withdrawnKeys" }}\n(.*)\{\{- end`).FindSubmatch(b)
	if body == nil {
		t.Fatal("no adc.withdrawnKeys in templates/_withdrawn.tpl")
	}
	out := map[string]string{}
	if err := yaml.Unmarshal(body[1], &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// schemaWithdrawn lists the keys values.schema.json describes as withdrawn.
func schemaWithdrawn(t *testing.T) map[string]string {
	t.Helper()
	b, err := os.ReadFile("values.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var s map[string]any
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	var walk func(prefix string, node map[string]any)
	walk = func(prefix string, node map[string]any) {
		props, _ := node["properties"].(map[string]any)
		for k, v := range props {
			child, _ := v.(map[string]any)
			if d, _ := child["description"].(string); strings.HasPrefix(d, "withdrawn: ") {
				out[prefix+k] = strings.TrimPrefix(d, "withdrawn: ")
				continue
			}
			walk(prefix+k+".", child)
		}
	}
	walk("", s)
	return out
}

// IT-HELM-06, -14, -20: every withdrawn key is rejected naming the key and
// its replacement; an unknown key is rejected by the schema naming it.
func TestWithdrawnKeys(t *testing.T) {
	table, inSchema := withdrawnTable(t), schemaWithdrawn(t)
	if !maps.Equal(table, inSchema) {
		t.Fatalf("templates/_withdrawn.tpl and values.schema.json disagree:\ntpl:    %v\nschema: %v",
			slices.Sorted(maps.Keys(table)), slices.Sorted(maps.Keys(inSchema)))
	}
	for _, key := range []string{
		// Named in IT-HELM-06, -14, -20.
		"runtime.kagent.harnessProfiles", "runtime.kagent.reasoning", "runtime.kagent.gitBranchTemplate",
		"runtime.egressGateway.llmListenerPort", "runtime.egressGateway.llmBaseUrl", "webhooks",
		"endpoints.agents", "endpoints.webhookExternalURL", "inboundProxy", "workers",
		"gitRepositories.rwBranchReminder", "catalog", "inbound.proxy", "models.available",
		"limits.rateLimits", "namespaces.system", "runtime.kagent.gatewayToken",
		"telemetry.sampling", "ingress.gateway.rateLimit",
	} {
		if _, ok := table[key]; !ok {
			t.Errorf("%s missing from the withdrawn keys", key)
		}
	}
	// One render with every withdrawn key set: each is reported.
	all := map[string]any{}
	for _, key := range slices.Sorted(maps.Keys(table)) {
		set(all, key, map[string]any{"x": 1})
	}
	b, _ := yaml.Marshal(all)
	_, errOut := render(t, string(b))
	for key, why := range table {
		if want := key + ": withdrawn key; replacement: " + why; !strings.Contains(errOut, want) {
			t.Errorf("missing %q in:\n%s", want, errOut)
		}
	}
	// Each key alone fails too (no other key masks it).
	for _, key := range []string{"inbound.proxy", "models.available", "namespaces.system"} {
		wantErr(t, key+": withdrawn key", nest(key, true))
	}
	wantErr(t, "runtime.kagent: Additional property surprise is not allowed", nest("runtime.kagent.surprise", 1))
	wantErr(t, "ingress.cloudflareTunnel.enabled", nest("ingress.cloudflareTunnel.enabled", true))
	wantErr(t, "Additional property create is not allowed", nest("namespaces.create", false))
}
