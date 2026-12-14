package configmap_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest/githttp"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore/gitops"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore/store"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
	"github.com/lago-morph/agent-dev-console/pkg/storage/graph"
)

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// viewIn builds the v1alpha1 object kind/name against s (same id if s holds
// it) and returns its graph.View with names resolved in s.
func viewIn(t *testing.T, s objectstore.Snapshot, kind core.Kind, name string, spec any) core.Object {
	t.Helper()
	id, ok := s.IDOf(kind, name)
	if !ok {
		id = newUUID()
	}
	v, err := graph.View(rec(kind, id, name, spec), s.NameOf)
	if err != nil {
		t.Fatalf("View: %v", err)
	}
	return v
}

func workerRefs(s objectstore.Snapshot, kind core.Kind, names []string) []v1alpha1.WorkerRef {
	var out []v1alpha1.WorkerRef
	for _, n := range names {
		id, _ := s.IDOf(kind, n)
		out = append(out, wref(id, false))
	}
	return out
}

// TestObjectStoreContractWithView runs the ObjectStore contract suite on the
// git-backed store (C2) with the configmap codec and the v1alpha1 view
// (graph.View) instead of the store's test codec and view (adc-5fz.8).
func TestObjectStoreContractWithView(t *testing.T) {
	codec := newBackend().Codec()
	contracttest.ObjectStore(t, func(t *testing.T) contracttest.ObjectStoreHarness {
		srv := githttp.New(t)
		srv.Commit("seed", map[string][]byte{"console/README.md": []byte("managed by the console\n")})
		w, err := gitops.New(gitops.Config{
			URL: srv.URL(), Branch: githttp.Branch, Path: "console", Dir: t.TempDir(),
			Author: gitops.Identity{Name: "bot", Email: "bot@noreply.invalid"}, Depth: 50,
		})
		if err != nil {
			t.Fatal(err)
		}
		st, err := store.New(store.Config{Writer: w, Codec: codec,
			View: func(o storage.Object, names store.NameLookup) (core.Object, error) { return graph.View(o, names) }})
		if err != nil {
			t.Fatal(err)
		}
		if err := st.Start(context.Background()); err != nil {
			t.Fatalf("Start: %v", err)
		}
		return contracttest.ObjectStoreHarness{
			Store: st,
			Prompt: func(s objectstore.Snapshot, name, text string) core.Object {
				return viewIn(t, s, core.KindPrompt, name, &v1alpha1.PromptSpec{CommonSpec: v1alpha1.CommonSpec{Permissions: perms(false, false)}, Text: text})
			},
			Model: func(s objectstore.Snapshot, name string) core.Object {
				return viewIn(t, s, core.KindModel, name, &v1alpha1.ModelSpec{
					CommonSpec: v1alpha1.CommonSpec{Permissions: perms(true, false)},
					Provider:   v1alpha1.ModelProviderAnthropic, ModelID: "claude-haiku-5-5", BaseURL: "https://api.anthropic.com",
					SecretRef: &v1alpha1.SecretKeyRef{Name: "anthropic", Key: "api_key"},
				})
			},
			Endpoint: func(s objectstore.Snapshot, name string) core.Object {
				return viewIn(t, s, core.KindEndpoint, name, &v1alpha1.EndpointSpec{
					CommonSpec: v1alpha1.CommonSpec{Permissions: perms(true, false)},
					Type:       v1alpha1.EndpointTypeOpen, Internal: true,
				})
			},
			Worker: func(s objectstore.Snapshot, name string, models, endpoints []string) core.Object {
				return viewIn(t, s, core.KindWorker, name, &v1alpha1.WorkerSpec{
					CommonSpec: v1alpha1.CommonSpec{Permissions: perms(false, false)},
					ModelRefs:  workerRefs(s, core.KindModel, models), EndpointRefs: workerRefs(s, core.KindEndpoint, endpoints),
				})
			},
		}
	})
}
