package egress

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/kobj"
)

// KagentAPIVersion is the kagent API of EgressPolicy (docs/06 §4; kagent
// v1.1.0-beta1, platform/versions.yaml).
const KagentAPIVersion = "api.kagent.dev/v1alpha3"

// Gateway-token constants (docs/06 §2.4 item 1, docs/04 §4.2.6).
const (
	// TokenBytes is the token length: 256 bits.
	TokenBytes = 32
	// LabelType / TypeGatewayToken label the token's value Secret.
	LabelType        = "console.adc.dev/type"
	TypeGatewayToken = "gateway-token"
)

// EgressPolicyName is the EgressPolicy <a>-egress of a Runtime Agent with
// egress (docs/06 §1.2); package agent references it from the Agent.
func EgressPolicyName(runtimeAgent string) string { return runtimeAgent + "-egress" }

// TokenSecretName is the ExternalSecret (and Secret) <a>-gw-token in the
// runtime namespace (docs/06 §1.2, §2.4 item 2).
func TokenSecretName(runtimeAgent string) string { return runtimeAgent + "-gw-token" }

// Worker returns, for every Runtime Agent of w with at least one Connection
// or GitRepository, its egress objects (part of
// runtime.RuntimeAdapter.GenerateWorker; docs/04 §3.7 GatewayToken, §7.4;
// docs/06 §2.4, §4): the ExternalSecret <a>-gw-token, for a store outside
// Kubernetes the PushSecret of the token's value Secret, and the
// EgressPolicy <a>-egress. Nothing for the others (IT-RAG-07).
//
// It writes a new 256-bit token for each such agent through the
// CredentialStore on every call: the store keeps an existing token
// (WriteSystemValue create-only, provisional decision 2 of
// docs/owner-review/2026-12-14-orch/adc-mk9.md, F0 bead adc-xq7.5), so a
// token is created on the first save that needs it and never rotated.
// Errors: *errs.UnavailableError{secretStore}.
func (g *Generator) Worker(ctx context.Context, w runtime.WorkerDesired) ([]core.Manifest, error) {
	var objs []*unstructured.Unstructured
	for _, a := range w.RuntimeAgents {
		if len(a.Connections) == 0 {
			continue
		}
		if err := g.writeToken(ctx, a.Name); err != nil {
			return nil, err
		}
		owner := kobj.Owner{Kind: core.KindWorker, Name: w.Worker, RuntimeAgent: a.Name}
		objs = append(objs, kobj.ExternalSecret(g.cfg.RuntimeNamespace, TokenSecretName(a.Name), owner, g.cfg.TokenStore,
			[]kobj.ExternalSecretData{{SecretKey: TokenProperty, RemoteKey: g.tokenStoreKey(a.Name), Property: TokenProperty}}, nil))
		if !g.cfg.TokenStoreInKubernetes {
			objs = append(objs, kobj.PushSecret(g.cfg.ConsoleNamespace, g.TokenValueSecretName(a.Name), owner, g.cfg.TokenStore,
				TokenProperty, g.TokenRemoteKey(a.Name), TokenProperty))
		}
		objs = append(objs, g.egressPolicy(owner, a.Name))
	}
	return kobj.Manifests(objs...)
}

// writeToken writes a fresh token for the Runtime Agent; the store keeps an
// existing one.
func (g *Generator) writeToken(ctx context.Context, runtimeAgent string) error {
	if g.store == nil {
		return errors.New("egress: no CredentialStore for the gateway tokens")
	}
	token := make([]byte, TokenBytes)
	if _, err := rand.Read(token); err != nil {
		return fmt.Errorf("egress: gateway token: %w", err)
	}
	err := g.store.WriteSystemValue(ctx, g.TokenRemoteKey(runtimeAgent), TokenProperty, token,
		map[string]string{LabelType: TypeGatewayToken})
	if err == nil {
		return nil
	}
	var ue *errs.UnavailableError
	if errors.As(err, &ue) {
		return err
	}
	return fmt.Errorf("egress: gateway token of %s: %w: %w", runtimeAgent, &errs.UnavailableError{Dependency: errs.DependencySecretStore}, err)
}

// egressPolicy is EgressPolicy <a>-egress: one destination, the egress
// gateway origin, injecting the agent's token into the token header
// (docs/06 §4, verified G1 SP-02, SP-03).
func (g *Generator) egressPolicy(owner kobj.Owner, runtimeAgent string) *unstructured.Unstructured {
	u := kobj.New(KagentAPIVersion, "EgressPolicy", g.cfg.RuntimeNamespace, EgressPolicyName(runtimeAgent), owner)
	u.Object["spec"] = map[string]any{"destinations": []any{map[string]any{
		"origin": g.cfg.BaseURL,
		"authentication": map[string]any{
			"header":       g.cfg.TokenHeader,
			"prefix":       "",
			"secretKeyRef": map[string]any{"name": TokenSecretName(runtimeAgent), "key": TokenProperty},
		},
	}}}
	return u
}
