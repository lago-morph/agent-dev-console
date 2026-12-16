package validate_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
	"github.com/lago-morph/agent-dev-console/pkg/storage/validate"
)

const (
	tWorker  = "00000000-0000-4000-8000-000000000001"
	tWorker2 = "00000000-0000-4000-8000-000000000002"
	tModel   = "00000000-0000-4000-8000-000000000003"
	tModel2  = "00000000-0000-4000-8000-000000000004"
	tConn    = "00000000-0000-4000-8000-000000000005"
	tRepo    = "00000000-0000-4000-8000-000000000006"
	tPrompt  = "00000000-0000-4000-8000-000000000007"
	tPrompt2 = "00000000-0000-4000-8000-000000000008"
	tCredKey = "00000000-0000-4000-8000-000000000009"
	tCredGen = "00000000-0000-4000-8000-00000000000a"
	tCredWh  = "00000000-0000-4000-8000-00000000000b"
	tCredBt  = "00000000-0000-4000-8000-00000000000c"
	tEp      = "00000000-0000-4000-8000-00000000000d"
	tEp2     = "00000000-0000-4000-8000-00000000000e"
	tMissing = "00000000-0000-4000-8000-0000000000ff"
)

func trec(kind core.Kind, id, name string, spec any) storage.Object {
	return &storage.Record{Kind: kind, ID: id, Name: name, SchemaVersion: storage.SchemaV1Alpha1, Spec: spec}
}

func lr(id string) *v1alpha1.LocalObjectRef { return &v1alpha1.LocalObjectRef{ID: id} }

func wrs(ids ...string) []v1alpha1.WorkerRef {
	var out []v1alpha1.WorkerRef
	for _, id := range ids {
		out = append(out, v1alpha1.WorkerRef{LocalObjectRef: v1alpha1.LocalObjectRef{ID: id}})
	}
	return out
}

// validTree has every kind of relation; it passes Tree.
func validTree() []storage.Object {
	return []storage.Object{
		trec(core.KindWorker, tWorker, "review", &v1alpha1.WorkerSpec{
			SystemPrompt:      []v1alpha1.PromptChainItem{{PromptRef: lr(tPrompt)}},
			ModelRefs:         wrs(tModel, tModel2),
			ConnectionRefs:    wrs(tConn),
			GitRepositoryRefs: wrs(tRepo),
			EndpointRefs:      wrs(tEp, tEp2),
		}),
		// A Worker and a Model may share a name (DM-INV-04 is per kind).
		trec(core.KindWorker, tWorker2, "alpha", &v1alpha1.WorkerSpec{}),
		trec(core.KindModel, tModel, "alpha", &v1alpha1.ModelSpec{CredentialRef: lr(tCredKey)}),
		trec(core.KindModel, tModel2, "beta", &v1alpha1.ModelSpec{CredentialRef: lr(tCredBt)}),
		trec(core.KindConnection, tConn, "github", &v1alpha1.ConnectionSpec{Credential: &v1alpha1.CredentialBinding{CredentialRef: lr(tCredGen)}}),
		trec(core.KindGitRepository, tRepo, "widgets", &v1alpha1.GitRepositorySpec{Auth: &v1alpha1.GitAuth{CredentialRef: lr(tCredWh)}}),
		trec(core.KindPrompt, tPrompt, "base", &v1alpha1.PromptSpec{}),
		trec(core.KindPrompt, tPrompt2, "extra", &v1alpha1.PromptSpec{}),
		trec(core.KindCredential, tCredKey, "key", &v1alpha1.CredentialSpec{Type: v1alpha1.CredentialTypeAPIKey}),
		trec(core.KindCredential, tCredGen, "gen", &v1alpha1.CredentialSpec{Type: v1alpha1.CredentialTypeGeneric}),
		trec(core.KindCredential, tCredWh, "wh", &v1alpha1.CredentialSpec{Type: v1alpha1.CredentialTypeWebhookSharedSecret}),
		trec(core.KindCredential, tCredBt, "bt", &v1alpha1.CredentialSpec{Type: v1alpha1.CredentialTypeBearerToken}),
		trec(core.KindEndpoint, tEp, "hooks", &v1alpha1.EndpointSpec{Type: v1alpha1.EndpointTypeWebhook, CredentialRef: lr(tCredWh)}),
		trec(core.KindEndpoint, tEp2, "api", &v1alpha1.EndpointSpec{Type: v1alpha1.EndpointTypeBearerToken, CredentialRef: lr(tCredBt)}),
		trec(core.KindEndpoint, "00000000-0000-4000-8000-00000000000f", "secret", &v1alpha1.EndpointSpec{
			Type: v1alpha1.EndpointTypeBearerToken, SecretRef: &v1alpha1.SecretKeyRef{Name: "s", Key: "k"}}),
	}
}

// edit returns validTree with the object of id changed by mut.
func edit(id string, mut func(o *storage.Record)) []storage.Object {
	objs := validTree()
	for _, o := range objs {
		if o.GetID() == id {
			mut(o.(*storage.Record))
		}
	}
	return objs
}

func fields(t *testing.T, err error) []errs.FieldError {
	t.Helper()
	if err == nil {
		return nil
	}
	var ve *errs.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("error %T, want *errs.ValidationError", err)
	}
	return ve.Fields
}

type want struct{ path, code string }

func TestValidateTree(t *testing.T) {
	ref := func(k core.Kind, n string) core.ObjectRef { return core.ObjectRef{Kind: k, Name: n} }
	long := strings.Repeat("w", 58) // -alpha: 64 characters, -beta: 63
	for _, tc := range []struct {
		name    string
		objs    []storage.Object
		changed []core.ObjectRef
		want    []want
	}{
		{"valid", validTree(), nil, nil},
		{"DM-INV-04 duplicate name per kind", edit(tPrompt2, func(o *storage.Record) { o.Name = "base" }), nil, []want{
			{"Prompt/base.metadata.name", validate.CodeNameTaken}, {"Prompt/base.metadata.name", validate.CodeNameTaken},
		}},
		{"DM-INV-04 Connection and GitRepository share names", edit(tRepo, func(o *storage.Record) { o.Name = "github" }),
			[]core.ObjectRef{ref(core.KindGitRepository, "github")}, []want{{"metadata.name", validate.CodeNameTaken}}},
		{"DM-INV-43 rename onto an existing name", edit(tPrompt2, func(o *storage.Record) { o.Name = "base" }),
			[]core.ObjectRef{ref(core.KindPrompt, "base")}, []want{{"metadata.name", validate.CodeNameTaken}, {"metadata.name", validate.CodeNameTaken}}},
		{"DM-INV-06 missing Model", edit(tWorker, func(o *storage.Record) { o.Spec.(*v1alpha1.WorkerSpec).ModelRefs[1].ID = tMissing }),
			[]core.ObjectRef{ref(core.KindWorker, "review")}, []want{{"spec.modelRefs[1].id", validate.CodeReferenceNotFound}}},
		{"DM-INV-06 id of the wrong kind", edit(tWorker, func(o *storage.Record) { o.Spec.(*v1alpha1.WorkerSpec).SystemPrompt[0].PromptRef.ID = tModel }),
			[]core.ObjectRef{ref(core.KindWorker, "review")}, []want{{"spec.systemPrompt[0].promptRef.id", validate.CodeReferenceNotFound}}},
		{"DM-INV-06 Connection credential", edit(tConn, func(o *storage.Record) { o.Spec.(*v1alpha1.ConnectionSpec).Credential.CredentialRef.ID = tMissing }),
			nil, []want{{"Connection/github.spec.credential.credentialRef.id", validate.CodeReferenceNotFound}}},
		{"DM-INV-06 Connection origin credential", edit(tConn, func(o *storage.Record) {
			s := o.Spec.(*v1alpha1.ConnectionSpec)
			s.Credential = nil
			s.Egress.Origins = []v1alpha1.EgressOrigin{
				{Name: "api", Credential: &v1alpha1.CredentialBinding{CredentialRef: lr(tCredGen)}},
				{Name: "uploads"},
				{Name: "es", Credential: &v1alpha1.CredentialBinding{CredentialRef: lr(tMissing)}},
			}
		}), nil, []want{{"Connection/github.spec.egress.origins[2].credential.credentialRef.id", validate.CodeReferenceNotFound}}},
		{"DM-INV-06 GitRepository credential", edit(tRepo, func(o *storage.Record) { o.Spec.(*v1alpha1.GitRepositorySpec).Auth.CredentialRef.ID = tMissing }),
			nil, []want{{"GitRepository/widgets.spec.auth.credentialRef.id", validate.CodeReferenceNotFound}}},
		{"DM-INV-06 connectionRefs and gitRepositoryRefs", edit(tWorker, func(o *storage.Record) {
			s := o.Spec.(*v1alpha1.WorkerSpec)
			s.ConnectionRefs[0].ID, s.GitRepositoryRefs[0].ID = tRepo, tConn
		}), nil, []want{
			{"Worker/review.spec.connectionRefs[0].id", validate.CodeReferenceNotFound},
			{"Worker/review.spec.gitRepositoryRefs[0].id", validate.CodeReferenceNotFound},
		}},
		{"DM-INV-38 subscribed Endpoint exists", edit(tWorker, func(o *storage.Record) { o.Spec.(*v1alpha1.WorkerSpec).EndpointRefs[0].ID = tMissing }),
			nil, []want{{"Worker/review.spec.endpointRefs[0].id", validate.CodeReferenceNotFound}}},
		{"DM-INV-14 Model credential type", edit(tModel, func(o *storage.Record) { o.Spec.(*v1alpha1.ModelSpec).CredentialRef.ID = tCredGen }),
			[]core.ObjectRef{ref(core.KindModel, "alpha")}, []want{{"spec.credentialRef.id", errs.CodeCredentialTypeMismatch}}},
		{"DM-INV-34 webhook Endpoint credential type", edit(tEp, func(o *storage.Record) { o.Spec.(*v1alpha1.EndpointSpec).CredentialRef.ID = tCredBt }),
			[]core.ObjectRef{ref(core.KindEndpoint, "hooks")}, []want{{"spec.credentialRef.id", errs.CodeCredentialTypeMismatch}}},
		{"DM-INV-34 bearer-token Endpoint credential type", edit(tEp2, func(o *storage.Record) { o.Spec.(*v1alpha1.EndpointSpec).CredentialRef.ID = tCredKey }),
			[]core.ObjectRef{ref(core.KindEndpoint, "api")}, []want{{"spec.credentialRef.id", errs.CodeCredentialTypeMismatch}}},
		{"DM-INV-02 Runtime Agent id too long", edit(tWorker, func(o *storage.Record) { o.Name = long }),
			[]core.ObjectRef{ref(core.KindWorker, long)}, []want{{"spec.modelRefs[0].id", validate.CodeRuntimeAgentIDInvalid}}},
		{"DM-INV-02 by a Model rename", edit(tModel2, func(o *storage.Record) { o.Name = strings.Repeat("m", 60) }),
			[]core.ObjectRef{ref(core.KindModel, strings.Repeat("m", 60))}, []want{{"Worker/review.spec.modelRefs[1].id", validate.CodeRuntimeAgentIDInvalid}}},
		{"DM-INV-05 Worker a-b + Model c vs Worker a + Model b-c", []storage.Object{
			trec(core.KindWorker, tWorker, "a-b", &v1alpha1.WorkerSpec{ModelRefs: wrs(tModel)}),
			trec(core.KindWorker, tWorker2, "a", &v1alpha1.WorkerSpec{ModelRefs: wrs(tModel2)}),
			trec(core.KindModel, tModel, "c", &v1alpha1.ModelSpec{}),
			trec(core.KindModel, tModel2, "b-c", &v1alpha1.ModelSpec{}),
		}, []core.ObjectRef{ref(core.KindWorker, "a")}, []want{{"spec.modelRefs[0].id", validate.CodeRuntimeAgentIDTaken}}},
		// A violation that does not involve the changed object is not
		// reported for its save.
		{"unrelated violation", edit(tConn, func(o *storage.Record) { o.Spec.(*v1alpha1.ConnectionSpec).Credential.CredentialRef.ID = tMissing }),
			[]core.ObjectRef{ref(core.KindPrompt, "base")}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []want
			for _, f := range fields(t, validate.Tree(tc.objs, tc.changed...)) {
				got = append(got, want{f.Path, f.Code})
				if f.Message == "" {
					t.Errorf("%s: empty message", f.Path)
				}
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestValidateTreeMessages(t *testing.T) {
	err := validate.Tree(edit(tWorker, func(o *storage.Record) { o.Spec.(*v1alpha1.WorkerSpec).ModelRefs[0].ID = tPrompt }))
	if err == nil || !strings.Contains(err.Error(), "it is Prompt base") {
		t.Errorf("wrong-kind reference: %v", err)
	}
	err = validate.Tree([]storage.Object{
		trec(core.KindWorker, tWorker, "a-b", &v1alpha1.WorkerSpec{ModelRefs: wrs(tModel)}),
		trec(core.KindWorker, tWorker2, "a", &v1alpha1.WorkerSpec{ModelRefs: wrs(tModel2)}),
		trec(core.KindModel, tModel, "c", &v1alpha1.ModelSpec{}),
		trec(core.KindModel, tModel2, "b-c", &v1alpha1.ModelSpec{}),
	})
	if f := fields(t, err); len(f) != 2 || !strings.Contains(f[0].Message, `"a-b-c"`) {
		t.Errorf("DM-INV-05 both Workers: %v", err)
	}
}
