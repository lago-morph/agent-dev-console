package api

import (
	"encoding/json"
	"net/http"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
)

// flagsResult is <Kind>FlagsResult (E11).
type flagsResult struct {
	resource
	AffectedWorkers []string `json:"affectedWorkers"`
}

// mutate runs one write through the ObjectStore (docs/04 §3.2 steps 3-8)
// and returns the tree at the new head, or writes the error.
func (s *Server) mutate(w http.ResponseWriter, r *http.Request, m objectstore.Mutation) (*tree, bool) {
	m.Actor = principal(r.Context())
	res, err := s.d.Store.Mutate(r.Context(), m)
	if err != nil {
		s.writeError(w, r, err)
		return nil, false
	}
	snap, err := s.d.Store.At(r.Context(), res.MergeCommit)
	if err == nil {
		var t *tree
		if t, err = newTree(snap); err == nil {
			w.Header().Set("X-ADC-Commit", string(res.MergeCommit))
			return t, true
		}
	}
	s.writeError(w, r, err)
	return nil, false
}

// respond writes the representation of ref in t (docs/04 §3.2 step 11).
func (s *Server) respond(w http.ResponseWriter, r *http.Request, t *tree, ref core.ObjectRef, status int) {
	res, err := s.resource(principal(r.Context()), t, ref)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	if status == http.StatusCreated {
		w.Header().Set("Location", "/api/v1/"+storage.KindPlural(ref.Kind)+"/"+ref.Name)
	}
	writeJSON(w, status, res)
}

// bodyName reads metadata.name of a write body for the commit message; the
// strict decode happens in Build.
func bodyName(body []byte) string {
	var req struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
	}
	_ = json.Unmarshal(body, &req)
	return req.Metadata.Name
}

// create implements E4 for every kind.
func (s *Server) create(w http.ResponseWriter, r *http.Request, kind core.Kind, base BaseCommit) {
	body, err := readBody(r)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	ctx, p, name := r.Context(), principal(r.Context()), bodyName(body)
	t, ok := s.mutate(w, r, objectstore.Mutation{
		Verb: "create", Primary: core.ObjectRef{Kind: kind, Name: name}, BaseCommit: core.CommitSHA(base),
		Build: s.save(ctx, p, kind, "", newStableID(), body, false), Revalidate: s.revalidate(ctx, core.ObjectRef{Kind: kind, Name: name}),
	})
	if ok {
		s.respond(w, r, t, core.ObjectRef{Kind: kind, Name: name}, http.StatusCreated)
	}
}

// update implements E6 (patch false) and E7 (patch true) for every kind; a
// different metadata.name renames the object (docs/04 §4.3.5 E6).
func (s *Server) update(w http.ResponseWriter, r *http.Request, kind core.Kind, name string, base BaseCommit, patch bool) {
	body, err := readBody(r)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	ctx, p := r.Context(), principal(r.Context())
	newName := name
	if !patch {
		newName = bodyName(body)
	} else {
		var pm struct {
			Metadata *struct {
				Name *string `json:"name"`
			} `json:"metadata"`
		}
		if json.Unmarshal(body, &pm) == nil && pm.Metadata != nil && pm.Metadata.Name != nil {
			newName = *pm.Metadata.Name
		}
	}
	t, ok := s.mutate(w, r, objectstore.Mutation{
		Verb: "update", Primary: core.ObjectRef{Kind: kind, Name: newName}, BaseCommit: core.CommitSHA(base),
		Build: s.save(ctx, p, kind, name, "", body, patch), Revalidate: s.revalidate(ctx, core.ObjectRef{Kind: kind, Name: newName}),
	})
	if ok {
		s.respond(w, r, t, core.ObjectRef{Kind: kind, Name: newName}, http.StatusOK)
	}
}

// delete implements E8 for every kind; a Credential's value is deleted
// after the merge (FR-045).
func (s *Server) delete(w http.ResponseWriter, r *http.Request, kind core.Kind, name string, base BaseCommit) {
	ref := core.ObjectRef{Kind: kind, Name: name}
	ctx := r.Context()
	var cred storage.Object
	if kind == core.KindCredential {
		if snap, err := s.at(ctx, base); err == nil {
			if t, err := newTree(snap); err == nil {
				_, cred, _ = t.get(ref)
			}
		}
	}
	if _, ok := s.mutate(w, r, objectstore.Mutation{
		Verb: "delete", Primary: ref, BaseCommit: core.CommitSHA(base),
		Build: s.remove(ctx, principal(ctx), ref), Revalidate: s.revalidateDelete(ctx, ref),
	}); ok {
		if cred != nil {
			s.deleteCredentialValue(ctx, cred)
		}
		w.WriteHeader(http.StatusOK)
	}
}

// flags implements E11 for every kind.
func (s *Server) flags(w http.ResponseWriter, r *http.Request, kind core.Kind, name string, base BaseCommit) {
	body, err := readBody(r)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	var f Flags
	if err := decodeStrict(body, &f, "flags"); err != nil {
		s.writeError(w, r, err)
		return
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(body, &raw) != nil || raw["adminEdit"] == nil || raw["adminConnect"] == nil {
		s.writeError(w, r, &errs.ValidationError{Fields: []errs.FieldError{{Path: "flags", Code: CodeRequired, Message: "adminEdit and adminConnect are required"}}})
		return
	}
	ref := core.ObjectRef{Kind: kind, Name: name}
	ctx := r.Context()
	nf := core.Flags{AdminEdit: f.AdminEdit, AdminConnect: f.AdminConnect}
	// The commit message summary names the changed flags (docs/04 §4.3.5
	// E11); the old flags are read from the base commit.
	summary := "flags"
	if snap, err := s.d.Store.At(ctx, core.CommitSHA(base)); err == nil {
		if old, ok := snap.Flags(ref); ok {
			summary = flagsSummary(old, nf)
		}
	}
	m := objectstore.Mutation{
		Verb: "set-flags", Primary: ref, BaseCommit: core.CommitSHA(base), Summary: summary,
		Build: s.setFlags(ctx, principal(ctx), ref, nf), Revalidate: s.revalidate(ctx, ref),
	}
	t, ok := s.mutate(w, r, m)
	if !ok {
		return
	}
	res, err := s.resource(principal(ctx), t, ref)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, flagsResult{resource: res, AffectedWorkers: affectedWorkers(t, ref)})
}
