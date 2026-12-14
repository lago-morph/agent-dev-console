package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/credentials"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
)

// Credential values (docs/04 §3.2 step 7, §4.3.5 E13 / E16 and "Credential
// create with value"; docs/00 §19.2). A value is never logged and never in
// a response other than E16.

// credentialRef is what the CredentialStore needs of a stored Credential.
func credentialRef(so storage.Object) (credentials.CredentialRef, bool) {
	c, ok := so.SpecAny().(*v1alpha1.CredentialSpec)
	if !ok {
		return credentials.CredentialRef{}, false
	}
	return credentials.CredentialRef{
		ID: so.GetID(), Name: so.GetName(), Type: string(c.Type),
		StoreRef: c.Source.RemoteRef.StoreRef, RemoteKey: c.Source.RemoteRef.Key,
	}, true
}

// credentialValue decodes CredentialValueInput strictly into the store's
// value (the one key "value").
func credentialValue(raw []byte, path string) (credentials.Value, error) {
	var in CredentialValueInput
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, &errs.ValidationError{Fields: []errs.FieldError{{Path: path, Code: CodeRequired, Message: "a value is required"}}}
	}
	if err := decodeStrict(raw, &in, path); err != nil {
		return nil, err
	}
	if in.Data == "" {
		return nil, &errs.ValidationError{Fields: []errs.FieldError{{Path: path + ".data", Code: CodeRequired, Message: "the value must not be empty"}}}
	}
	return credentials.Value{"value": []byte(in.Data)}, nil
}

// writeValueError writes the Problem of a failed commit after the value was
// stored: valueStored tells the user that the stored value is already the
// new one (R0 R-b).
func (s *Server) writeValueError(w http.ResponseWriter, r *http.Request, err error) {
	p, typed := problemFor(err)
	if !typed {
		s.log.ErrorContext(r.Context(), "commit after a stored value failed", slog.String("path", r.URL.Path), slog.String("error", err.Error()))
	}
	p.ValueStored = ptr(true)
	writeProblem(w, r, p)
}

// CreateCredential implements E4 on credentials: validate and authorize,
// CredentialStore.Put, commit with valueVersion 1, and CredentialStore.Delete
// if the commit fails (compensation; docs/04 §4.3.5).
func (s *Server) CreateCredential(w http.ResponseWriter, r *http.Request, params CreateCredentialParams) {
	body, err := readBody(r)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	var req struct {
		Metadata json.RawMessage `json:"metadata"`
		Flags    json.RawMessage `json:"flags,omitempty"`
		Spec     json.RawMessage `json:"spec"`
		Value    json.RawMessage `json:"value"`
	}
	if err := decodeStrict(body, &req, ""); err != nil {
		s.writeError(w, r, err)
		return
	}
	value, err := credentialValue(req.Value, "value")
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	req.Value = nil
	write, _ := json.Marshal(struct {
		Metadata json.RawMessage `json:"metadata"`
		Flags    json.RawMessage `json:"flags,omitempty"`
		Spec     json.RawMessage `json:"spec"`
	}{req.Metadata, req.Flags, req.Spec})

	ctx, p, name, id := r.Context(), principal(r.Context()), bodyName(write), newStableID()
	ref := core.ObjectRef{Kind: core.KindCredential, Name: name}
	build := s.save(ctx, p, core.KindCredential, "", id, write, false)
	// Validate and authorize before the value is stored (docs/04 §4.3.5:
	// (1) validate + authorize, (2) Put, (3) commit): Build is pure, so it
	// runs once here on the base snapshot and once more inside Mutate.
	var cs objectstore.ChangeSet
	base, err := s.at(ctx, params.XADCBaseCommit)
	if err == nil {
		cs, err = build(base)
	}
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	cref, _ := credentialRef(cs.Upserts[0].(storage.Object))
	if err := s.d.Credentials.Put(ctx, cref, value); err != nil {
		s.writeError(w, r, err)
		return
	}
	t, err := s.mutateTree(ctx, objectstore.Mutation{
		Actor: p, Verb: "create", Primary: ref, BaseCommit: core.CommitSHA(params.XADCBaseCommit),
		Build: build, Revalidate: s.revalidate(ctx, ref),
	}, w)
	if err != nil {
		if derr := s.d.Credentials.Delete(context.WithoutCancel(ctx), cref); derr != nil {
			s.log.ErrorContext(ctx, "compensating delete of a credential value failed", slog.String("credential", name), slog.String("error", derr.Error()))
			s.writeValueError(w, r, err)
			return
		}
		s.writeError(w, r, err)
		return
	}
	s.respond(w, r, t, ref, http.StatusCreated)
}

// at returns the snapshot at the base commit of a write; an unknown commit
// is the ValidationError of ObjectStore.Mutate (R0 item 20c).
func (s *Server) at(ctx context.Context, base BaseCommit) (objectstore.Snapshot, error) {
	snap, err := s.d.Store.At(ctx, core.CommitSHA(base))
	var nf *errs.NotFoundError
	if errors.As(err, &nf) {
		return nil, &errs.ValidationError{Fields: []errs.FieldError{{Path: "baseCommit", Code: errs.CodeUnknownCommit, Message: "commit " + string(base) + " is not known"}}}
	}
	return snap, err
}

// mutateTree runs a Mutation and returns the tree at the new head; it sets
// X-ADC-Commit on w.
func (s *Server) mutateTree(ctx context.Context, m objectstore.Mutation, w http.ResponseWriter) (*tree, error) {
	res, err := s.d.Store.Mutate(ctx, m)
	if err != nil {
		return nil, err
	}
	snap, err := s.d.Store.At(ctx, res.MergeCommit)
	if err != nil {
		return nil, err
	}
	t, err := newTree(snap)
	if err != nil {
		return nil, err
	}
	w.Header().Set("X-ADC-Commit", string(res.MergeCommit))
	return t, nil
}

// credentialAt returns the stored Credential name of a tree with its view.
func credentialAt(t *tree, name string) (core.Object, storage.Object, error) {
	ref := core.ObjectRef{Kind: core.KindCredential, Name: name}
	v, so, ok := t.get(ref)
	if !ok {
		return nil, nil, &errs.NotFoundError{Ref: ref}
	}
	return v, so, nil
}

// authorizeValue asks the PolicyEngine for displayValue / writeValue
// (DM-INV-08, DM-INV-09).
func (s *Server) authorizeValue(p core.Principal, a authz.Action, v core.Object) error {
	d := s.d.Policy.AuthorizeAction(p, a, v)
	if d.Allowed {
		return nil
	}
	reasons := d.Reasons
	if len(reasons) == 0 {
		reasons = []authz.DenialReason{{Code: authz.ReasonCredentialValue, Resource: v.Ref()}}
	}
	return &errs.ForbiddenError{Reasons: reasons}
}

// GetCredentialValueMeta implements E12: valueVersion and the last writer
// and time of the Credential's file from git; never the value.
func (s *Server) GetCredentialValueMeta(w http.ResponseWriter, r *http.Request, name ObjectName) {
	t, err := s.head(r)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	_, so, err := credentialAt(t, name)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	w.Header().Set("X-ADC-Commit", string(t.commit))
	writeJSON(w, http.StatusOK, valueMeta(t, so))
}

func valueMeta(t *tree, so storage.Object) CredentialValueMeta {
	m := t.meta[core.ObjectRef{Kind: core.KindCredential, Name: so.GetName()}]
	out := CredentialValueMeta{ValueVersion: so.SpecAny().(*v1alpha1.CredentialSpec).ValueVersion}
	if m.UpdatedBy != "" {
		out.UpdatedBy = ptr(m.UpdatedBy)
	}
	if !m.UpdatedAt.IsZero() {
		out.UpdatedAt = ptr(m.UpdatedAt.UTC())
	}
	return out
}

// SetCredentialValue implements E13: writeValue, CredentialStore.Put, then
// one write-value commit that bumps spec.valueVersion (the only git change
// of a value write). A failed commit answers with valueStored: the stored
// value is already the new one and the user retries (docs/04 §4.3.5).
func (s *Server) SetCredentialValue(w http.ResponseWriter, r *http.Request, name ObjectName, params SetCredentialValueParams) {
	body, err := readBody(r)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	value, err := credentialValue(body, "")
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	ctx, p := r.Context(), principal(r.Context())
	baseSnap, err := s.at(ctx, params.XADCBaseCommit)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	base, err := newTree(baseSnap)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	v, so, err := credentialAt(base, name)
	if err == nil {
		err = s.authorizeValue(p, authz.ActionWriteValue, v)
	}
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	cref, _ := credentialRef(so)
	if err := s.d.Credentials.Put(ctx, cref, value); err != nil {
		s.writeError(w, r, err)
		return
	}
	ref := core.ObjectRef{Kind: core.KindCredential, Name: name}
	t, err := s.mutateTree(ctx, objectstore.Mutation{
		Actor: p, Verb: "write-value", Primary: ref, BaseCommit: core.CommitSHA(params.XADCBaseCommit),
		Build: func(snap objectstore.Snapshot) (objectstore.ChangeSet, error) {
			var cs objectstore.ChangeSet
			t, err := newTree(snap)
			if err != nil {
				return cs, err
			}
			_, so, err := credentialAt(t, name)
			if err != nil {
				return cs, err
			}
			rec := &storage.Record{Kind: core.KindCredential, ID: so.GetID(), Name: name, SchemaVersion: storage.SchemaV1Alpha1,
				Spec: copySpec(core.KindCredential, so.SpecAny())}
			rec.Spec.(*v1alpha1.CredentialSpec).ValueVersion++
			after := t.with(rec, nil)
			var f fieldErrors
			gen, err := s.validateTree(ctx, &f, after, ref)
			if err != nil {
				return cs, err
			}
			if err := f.err(); err != nil {
				return cs, err
			}
			o, err := newObject(after.g, rec)
			if err != nil {
				return cs, err
			}
			cs.Upserts, cs.Generated = []core.Object{o}, gen
			return cs, nil
		},
		Revalidate: s.revalidate(ctx, ref),
	}, w)
	if err != nil {
		s.writeValueError(w, r, err)
		return
	}
	_, so, err = credentialAt(t, name)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, valueMeta(t, so))
}

// DisplayCredentialValue implements E16: the value from adc-push-<id> for a
// principal allowed to set it (displayValue); nothing else happens.
func (s *Server) DisplayCredentialValue(w http.ResponseWriter, r *http.Request, name ObjectName) {
	t, err := s.head(r)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	v, so, err := credentialAt(t, name)
	if err == nil {
		err = s.authorizeValue(principal(r.Context()), authz.ActionDisplayValue, v)
	}
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	cref, _ := credentialRef(so)
	val, err := s.d.Credentials.Display(r.Context(), cref)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, CredentialValue{Value: string(val["value"])})
}

// deleteCredentialValue deletes the value of a Credential whose deletion was
// merged (FR-045, docs/04 §4.3.5 E8). The object is gone either way; a
// failure is logged, not answered (the user cannot retry a delete of a
// deleted object).
func (s *Server) deleteCredentialValue(ctx context.Context, so storage.Object) {
	cref, ok := credentialRef(so)
	if !ok {
		return
	}
	if err := s.d.Credentials.Delete(context.WithoutCancel(ctx), cref); err != nil {
		s.log.ErrorContext(ctx, "credential value not deleted", slog.String("credential", cref.Name), slog.String("error", err.Error()))
	}
}
