package generator

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
	"github.com/lago-morph/agent-dev-console/pkg/prompt"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

// Generate returns the complete desired set of generated manifests for the
// tree of a snapshot (docs/04 §3.6; docs/00 §19.5), sorted by namespace,
// kind (lower case), name and apiVersion. It serves as the Generated set of
// objectstore.Mutation.Build and as Mutation.Revalidate on the merged tree
// (R0 decision 20a, bead adc-mee). Equal trees and configuration give equal
// output.
//
// Errors: *errs.ValidationError (references, Runtime Agent ids, prompt
// rendering) and the adapter's errors (*errs.UnsupportedError,
// *errs.UnavailableError).
func (g *Generator) Generate(ctx context.Context, s objectstore.Snapshot) ([]core.Manifest, error) {
	t, err := Load(s)
	if err != nil {
		return nil, err
	}
	p, err := g.Plan(ctx, t)
	if err != nil {
		return nil, err
	}
	return g.Manifests(ctx, p)
}

// Manifests hands the desired state of a plan to the backends, in this
// order: every Credential (with the namespaces of its credentialRef
// consumers), the Models and Prompts used by at least one Runtime Agent, the
// attached Connections and GitRepositories, every Worker with at least one
// Runtime Agent, every Endpoint (its runtime objects, then its side routes
// from the ingress backend); then it adds the routing table ConfigMap
// (RouteTableConfigMap), which has no runtime dependency.
func (g *Generator) Manifests(ctx context.Context, p *Plan) ([]core.Manifest, error) {
	t := p.Tree
	var out []core.Manifest
	add := func(ms []runtime.Manifest, err error) error {
		if err != nil {
			return err
		}
		out = append(out, ms...)
		return nil
	}

	usedModels := map[string]bool{}
	usedPrompts := map[string]bool{}
	for _, w := range p.Workers {
		for _, a := range w.RuntimeAgents {
			usedModels[a.Model] = true
			for _, s := range a.Prompt.Segments {
				if s.Source == prompt.SegmentSourcePrompt {
					usedPrompts[s.Name] = true
				}
			}
		}
	}

	// Consumers of each Credential through credentialRef (docs/06 §3.1):
	// used Models in the runtime namespace; attached Connections /
	// GitRepositories (incl. each origin credential of a Connection, docs/00
	// §31) and Endpoints (also disabled ones, A-07) in the console namespace.
	r := &refResolver{t: t}
	consumers := map[string]map[string]bool{}
	consume := func(cred, ns string) {
		if consumers[cred] == nil {
			consumers[cred] = map[string]bool{}
		}
		consumers[cred][ns] = true
	}
	for _, m := range t.Models {
		if usedModels[m.Name] && m.Spec.CredentialRef != nil {
			if n, ok := t.NameOf(core.KindCredential, m.Spec.CredentialRef.ID); ok {
				consume(n, g.cfg.RuntimeNamespace)
			}
		}
	}
	for _, c := range p.Connections {
		if c.Credential != nil && c.Credential.FromCredential != "" {
			consume(c.Credential.FromCredential, g.cfg.ConsoleNamespace)
		}
		for _, oc := range c.OriginCredentials {
			if oc.FromCredential != "" {
				consume(oc.FromCredential, g.cfg.ConsoleNamespace)
			}
		}
	}
	for _, e := range p.Endpoints {
		if e.Credential != nil && e.Credential.FromCredential != "" {
			consume(e.Credential.FromCredential, g.cfg.ConsoleNamespace)
		}
	}

	for _, c := range t.Credentials {
		var nss []string
		for ns := range consumers[c.Name] {
			nss = append(nss, ns)
		}
		sort.Strings(nss)
		if err := add(g.secrets.GenerateCredential(c, nss)); err != nil {
			return nil, err
		}
	}
	for _, m := range t.Models {
		if !usedModels[m.Name] {
			continue
		}
		var cred runtime.SecretKeyRef
		if s := slot(r, m.Spec.CredentialRef, m.Spec.SecretRef, "Model/"+m.Name+".spec"); s != nil {
			cred = *s
		}
		if err := add(g.adapter.GenerateModel(m, cred)); err != nil {
			return nil, err
		}
	}
	if err := r.err(); err != nil {
		return nil, err
	}
	for _, pr := range t.Prompts {
		if !usedPrompts[pr.Name] {
			continue
		}
		if err := add(g.adapter.GeneratePrompt(pr)); err != nil {
			return nil, err
		}
	}
	for _, c := range p.Connections {
		if err := add(g.adapter.GenerateConnection(c)); err != nil {
			return nil, err
		}
	}
	for _, w := range p.Workers {
		if len(w.RuntimeAgents) == 0 {
			continue
		}
		if err := add(g.adapter.GenerateWorker(ctx, w)); err != nil {
			return nil, err
		}
	}
	for _, e := range p.Endpoints {
		if err := add(g.adapter.GenerateEndpoint(e)); err != nil {
			return nil, err
		}
		if err := add(g.ingress.GenerateEndpointRoutes(e)); err != nil {
			return nil, err
		}
	}
	rt, err := RouteTableConfigMap(g.cfg.ConsoleNamespace, p.Routes)
	if err != nil {
		return nil, err
	}
	return sortManifests(append(out, rt))
}

// sortManifests orders manifests by their file path in the GitOps repo
// (console/generated/<namespace>/<kind-lowercase>/<name>.yaml, docs/04 §3.6)
// and then apiVersion; two manifests with the same path are an error.
func sortManifests(ms []core.Manifest) ([]core.Manifest, error) {
	key := func(m core.Manifest) string {
		return m.Namespace + "/" + strings.ToLower(m.Kind) + "/" + m.Name
	}
	sort.SliceStable(ms, func(i, j int) bool {
		if ki, kj := key(ms[i]), key(ms[j]); ki != kj {
			return ki < kj
		}
		return ms[i].APIVersion < ms[j].APIVersion
	})
	for i := 1; i < len(ms); i++ {
		if key(ms[i]) == key(ms[i-1]) {
			return nil, fmt.Errorf("generator: two generated objects with the path %s (%s, %s)", key(ms[i]), ms[i-1].APIVersion, ms[i].APIVersion)
		}
	}
	return ms, nil
}
