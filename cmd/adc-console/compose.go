package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"

	"github.com/lago-morph/agent-dev-console/pkg/api"
	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/authz/oidc"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/credentials/kubesecret"
	"github.com/lago-morph/agent-dev-console/pkg/endpoints"
	"github.com/lago-morph/agent-dev-console/pkg/ingress/gatewayapi"
	"github.com/lago-morph/agent-dev-console/pkg/models"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore/gitops"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore/store"
	"github.com/lago-morph/agent-dev-console/pkg/prompt"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/generator"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/agent"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/egress"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/inbound"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/sessions"
	"github.com/lago-morph/agent-dev-console/pkg/secretstore/eso"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
	"github.com/lago-morph/agent-dev-console/pkg/storage/configmap"
	"github.com/lago-morph/agent-dev-console/pkg/storage/defaults"
	"github.com/lago-morph/agent-dev-console/pkg/storage/graph"
)

// Options are the process settings that are not Helm values (flags).
type Options struct {
	// Namespace is the console namespace (<console-ns>, the pod's).
	Namespace string
	// CloneDir is the local clone of the GitOps repo (an emptyDir).
	CloneDir string
	// GitTokenFile holds the git token (the mounted gitops credential
	// Secret); "" sends no credential. Read on every remote command, so a
	// rotated Secret is picked up.
	GitTokenFile string
	// UI is the built console UI; nil serves none.
	UI fs.FS
	// OIDCClientSecretFile holds auth.oidc.clientSecret (the mounted
	// Secret).
	OIDCClientSecretFile string
	// AdminSubjectsFile is the admin subject list (ConfigMap adc-admins,
	// key subjects), re-read when it changes; "" is an empty list.
	AdminSubjectsFile string
	// SessionKeyFile holds the key that signs the session cookies (at least
	// 32 bytes); "" is a random key per process.
	SessionKeyFile string
	// OIDCClient reaches the IdP; nil is a client that propagates the trace
	// context (tracedClient).
	OIDCClient *http.Client
	// Kube is the Kubernetes client of the CredentialStore; nil is the
	// in-cluster client (the console's service account).
	Kube   kubernetes.Interface
	Logger *slog.Logger
}

// fromConfig fills the options no flag set from the configuration file:
// the console namespace (else podNamespace) and the mounted paths.
func (o *Options) fromConfig(cfg *Config, podNamespace string) {
	def := func(v *string, d string) {
		if *v == "" {
			*v = d
		}
	}
	def(&o.Namespace, cfg.ConsoleNamespace)
	def(&o.Namespace, podNamespace)
	if cfg.Mounts.WorkDir != "" {
		def(&o.CloneDir, path.Join(cfg.Mounts.WorkDir, "repo"))
	}
	def(&o.GitTokenFile, cfg.Mounts.GitopsToken)
	def(&o.OIDCClientSecretFile, cfg.Mounts.OIDCClientSecret)
	def(&o.AdminSubjectsFile, cfg.Mounts.AdminSubjects)
}

// Console is the composed console.
type Console struct {
	Server *api.Server
	Store  *store.Store
	gen    *generator.Generator
}

// Compose builds the console from its configuration (docs/04 §3.2): the
// configmap backend, the git-backed ObjectStore with the v1alpha1 view, the
// generator core with the Prompt Renderer and the Endpoint URL Resolver, the
// ModelCatalog, the PolicyEngine and the API server.
func Compose(ctx context.Context, cfg *Config, o Options) (*Console, error) {
	if o.Namespace == "" {
		return nil, errors.New("the console namespace is required (--namespace, consoleNamespace or POD_NAMESPACE)")
	}
	if o.CloneDir == "" {
		return nil, errors.New("the clone directory is required (--clone-dir or mounts.workDir)")
	}
	log := o.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	kd, err := defaults.Parse(cfg.Defaults)
	if err != nil {
		return nil, err
	}
	backend, err := configmap.New(configmap.Options{GitOpsPath: strings.TrimSuffix(cfg.GitOps.Path, "/") + "/", Namespace: o.Namespace, Flags: defaults.Flags(kd)})
	if err != nil {
		return nil, err
	}
	w, err := gitops.New(gitops.Config{
		URL: cfg.GitOps.RepoURL, Branch: cfg.GitOps.Branch, Path: cfg.GitOps.Path, Dir: o.CloneDir,
		Author: gitops.Identity{Name: cfg.GitOps.CommitAuthor.Name, Email: cfg.GitOps.CommitAuthor.Email},
		Depth:  50, Credential: tokenFile(o.GitTokenFile),
	})
	if err != nil {
		return nil, err
	}
	st, err := store.New(store.Config{
		Writer: w, Codec: backend.Codec(), FetchInterval: cfg.fetchInterval(),
		View: func(so storage.Object, n store.NameLookup) (core.Object, error) { return graph.View(so, n) },
	})
	if err != nil {
		return nil, err
	}
	catalog, err := models.NewModelCatalog(cfg.Models)
	if err != nil {
		return nil, err
	}
	resolver, err := endpoints.New(resolverConfig(cfg))
	if err != nil {
		return nil, err
	}
	renderer, err := prompt.New(prompt.Config{
		CloneInstructionsTemplate: cfg.GitRepositories.CloneInstructionsTemplate,
	})
	if err != nil {
		return nil, err
	}
	policy, err := authz.NewPolicyEngine(kd)
	if err != nil {
		return nil, err
	}

	authn, err := authenticator(ctx, cfg, o)
	if err != nil {
		return nil, err
	}

	kube := o.Kube
	if kube == nil {
		if kube, err = inClusterClient(); err != nil {
			return nil, err
		}
	}
	// The CredentialStore (C12; docs/04 §3.5, §4.2.6): value Secrets in the
	// console namespace.
	creds := kubesecret.New(kube, o.Namespace)

	// The Runtime Adapter (docs/04 §4.2.8): kagent is the only runtime
	// (docs/00 §32; C13-C15, pkg/runtime/kagent).
	adapter := kagent.New(kagentConfig(cfg, o.Namespace))
	// The secret store (docs/04 §4.4): ESO ExternalSecrets / PushSecrets of
	// the Credentials (pkg/secretstore/eso).
	secrets := eso.New(esoConfig(cfg, o.Namespace))

	// The SessionReader of the Worker session viewer (FR-242, FR-243).
	reader, err := sessions.New(sessions.Config{ControllerURL: cfg.kagentControllerURL(), RuntimeNamespace: cfg.Namespaces.Runtime,
		HTTPClient: tracedClient(30 * time.Second)})
	if err != nil {
		return nil, err
	}

	gen := generator.New(generatorConfig(cfg, o.Namespace), renderer, resolver, generator.Backends{
		Runtime: adapter, Secrets: secrets,
		// The ingress backend (docs/04 §4.4): Gateway API side routes.
		Ingress: gatewayapi.New(ingressConfig(cfg, o.Namespace)),
	})
	srv, err := api.New(api.Deps{
		Authenticator: authn, Policy: policy, Store: st, Credentials: creds,
		Generator: gen, KindDefaults: kd, Models: catalog, Codec: backend.Codec(),
		Endpoints: resolver, Runtime: adapter, Sessions: reader,
		Settings: api.Settings{
			ConsoleURL: cfg.Endpoints.External.URL, GitCloneRoot: cfg.GitRepositories.CloneRoot,
			Inbound: map[endpoints.Side]api.SideSettings{
				endpoints.SideInternal: {Ingress: cfg.Inbound.Internal.Ingress != nil, DNS: cfg.Inbound.Internal.DNS != nil},
				endpoints.SideExternal: {Ingress: cfg.Inbound.External.Ingress != nil, DNS: cfg.Inbound.External.DNS != nil},
			},
		},
		Secrets: api.SecretsConfig{StoreRef: cfg.Secrets.StoreRef.SecretStoreRef, RemoteKeyPrefix: cfg.Secrets.RemoteKeyPrefix},
		UI:      o.UI, Logger: log,
	})
	if err != nil {
		return nil, err
	}
	return &Console{Server: srv, Store: st, gen: gen}, nil
}

// Start clones the GitOps repo (committing the initial layout into an empty
// path) and regenerates the generated manifests (docs/04 §9.5).
func (c *Console) Start(ctx context.Context) error {
	if err := c.Store.Start(ctx); err != nil {
		return fmt.Errorf("gitops: %w", err)
	}
	if _, err := c.Store.Regenerate(ctx, func(s objectstore.Snapshot) ([]core.Manifest, error) { return c.gen.Generate(ctx, s) }); err != nil {
		return fmt.Errorf("regenerate: %w", err)
	}
	return nil
}

// Handler is the console's HTTP handler (API, login, UI) on port 8080.
func (c *Console) Handler() http.Handler { return c.Server.Handler() }

// authenticator is the OIDC Authenticator (C3; docs/04 §4.2.1): the
// callback is <endpoints.external.url>/auth/callback.
func authenticator(ctx context.Context, cfg *Config, o Options) (authz.Authenticator, error) {
	oc := oidc.Config{
		IssuerURL: cfg.Auth.OIDC.IssuerURL, ClientID: cfg.Auth.OIDC.ClientID,
		RedirectURL: strings.TrimSuffix(cfg.Endpoints.External.URL, "/") + "/auth/callback",
		Scopes:      cfg.Auth.OIDC.Scopes,
		GroupsClaim: cfg.Auth.OIDC.GroupsClaim, AdminGroup: cfg.Auth.AdminGroup, HTTPClient: o.OIDCClient,
	}
	if oc.HTTPClient == nil {
		oc.HTTPClient = tracedClient(0)
	}
	if o.OIDCClientSecretFile != "" {
		b, err := os.ReadFile(o.OIDCClientSecretFile)
		if err != nil {
			return nil, fmt.Errorf("auth.oidc.clientSecret: %w", err)
		}
		oc.ClientSecret = strings.TrimSpace(string(b))
	}
	if o.SessionKeyFile != "" {
		b, err := os.ReadFile(o.SessionKeyFile)
		if err != nil {
			return nil, fmt.Errorf("session key: %w", err)
		}
		oc.SessionKey = b
	}
	if o.AdminSubjectsFile != "" {
		oc.AdminSubjects = oidc.NewSubjectsFile(o.AdminSubjectsFile)
	}
	return oidc.New(ctx, oc)
}

// inClusterClient is the Kubernetes client of the pod's service account.
func inClusterClient() (kubernetes.Interface, error) {
	rc, err := rest.InClusterConfig()
	if err != nil {
		return nil, fmt.Errorf("kubernetes client for the CredentialStore: %w", err)
	}
	return kubernetes.NewForConfig(rc)
}

// tokenFile returns the git credential read from path.
func tokenFile(path string) func() (string, string, error) {
	if path == "" {
		return nil
	}
	return func() (string, string, error) {
		b, err := os.ReadFile(path)
		if err != nil {
			return "", "", err
		}
		return "x-access-token", strings.TrimSpace(string(b)), nil
	}
}

// kagentConfig is the kagent adapter's configuration from the Helm values
// (docs/04 §9.1): runtime.kagent.*, runtime.egressGateway.*,
// inbound.ingressGateway, inbound.kagentBackend, models.commonFields and
// secrets.storeRef.
func kagentConfig(cfg *Config, ns string) kagent.Config {
	k := cfg.Runtime.Kagent
	kc := kagent.Config{
		ConsoleNamespace: ns, RuntimeNamespace: cfg.Namespaces.Runtime,
		HarnessImage: k.Harness.Image, DefaultTemplateName: k.DefaultTemplate.Name,
		Agent:   agent.Config{HarnessName: k.Harness.Name, DefaultTemplateSpec: k.DefaultTemplate.Spec},
		Egress:  egress.Config{GatewayName: cfg.Runtime.EgressGateway.Name, ListenerPort: cfg.Runtime.EgressGateway.ListenerPort},
		Inbound: inbound.Config{IngressGateway: cfg.Inbound.IngressGateway.Name, KagentBackend: cfg.Inbound.KagentBackend.Name},
	}
	for _, f := range cfg.Models.CommonFields {
		kc.Agent.CommonFields = append(kc.Agent.CommonFields, f.Name)
	}
	return kc
}

// esoConfig is the ESO secret store's configuration: a store the chart
// creates (secrets.storeRef.create) is Kubernetes-backed.
func esoConfig(cfg *Config, ns string) eso.Config {
	ec := eso.Config{ConsoleNamespace: ns}
	if s := cfg.Secrets.StoreRef; s.Create {
		ec.KubernetesStore = &eso.StoreRef{Kind: s.Kind, Name: s.Name}
	}
	return ec
}

// ingressConfig is the Gateway API side routes' configuration from the Helm
// values (docs/04 §9.1): inbound.proxy.instances.
func ingressConfig(cfg *Config, ns string) gatewayapi.Config {
	return gatewayapi.Config{ConsoleNamespace: ns, ProxyInstances: resolverConfig(cfg).Instances}
}

func resolverConfig(cfg *Config) endpoints.Config {
	ec := endpoints.Config{InternalBaseURL: cfg.Inbound.Internal.BaseURL, ExternalBaseURL: cfg.Inbound.External.BaseURL}
	for _, in := range cfg.Inbound.Proxy.Instances {
		pi := endpoints.ProxyInstance{Name: in.Name, Ports: map[endpoints.Side]int{}}
		for _, s := range in.Sides {
			pi.Sides = append(pi.Sides, endpoints.Side(s))
		}
		for _, s := range []endpoints.Side{endpoints.SideInternal, endpoints.SideExternal} {
			if p, ok := in.Ports[string(s)]; ok {
				pi.Ports[s] = p
			}
		}
		ec.Instances = append(ec.Instances, pi)
	}
	return ec
}

func generatorConfig(cfg *Config, ns string) generator.Config {
	gc := generator.Config{
		ConsoleNamespace: ns, RuntimeNamespace: cfg.Namespaces.Runtime,
		CloneRoot: cfg.GitRepositories.CloneRoot,
		EgressURL: egress.Config{ConsoleNamespace: ns, GatewayName: cfg.Runtime.EgressGateway.Name,
			ListenerPort: cfg.Runtime.EgressGateway.ListenerPort}.ConnectionURL,
		Sides: map[endpoints.Side]generator.SideConfig{},
	}
	if g := cfg.Inbound.IngressGateway; g.Name != "" {
		gc.InboundUpstream = fmt.Sprintf("http://%s.%s.svc.cluster.local:%d", g.Name, ns, g.ListenerPort)
	}
	for side, s := range map[endpoints.Side]InboundSide{endpoints.SideInternal: cfg.Inbound.Internal, endpoints.SideExternal: cfg.Inbound.External} {
		var sc generator.SideConfig
		if s.Ingress != nil {
			sc.Ingress = &runtime.IngressConfig{Hostname: s.Ingress.Hostname, Gateway: runtime.GatewayRef{
				Name: s.Ingress.Gateway.Name, Namespace: s.Ingress.Gateway.Namespace, SectionName: s.Ingress.Gateway.SectionName}}
		}
		if s.DNS != nil {
			sc.DNS = &runtime.DNSConfig{Provider: s.DNS.Provider, Zone: s.DNS.Zone}
		}
		gc.Sides[side] = sc
	}
	return gc
}
