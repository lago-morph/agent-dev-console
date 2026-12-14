package api

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/generator"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
)

// resource is the representation of one object of any kind (docs/04
// §4.3.1: {kind, metadata, flags, spec, allowedActions}; api/openapi.yaml
// <Kind>Resource). Spec is the kind's API spec; Modes and Enabled are set
// for Endpoints only (R0 R-a).
type resource struct {
	Kind           Kind            `json:"kind"`
	Metadata       Metadata        `json:"metadata"`
	Flags          Flags           `json:"flags"`
	Spec           json.RawMessage `json:"spec"`
	Modes          *[]Mode         `json:"modes,omitempty"`
	Enabled        *bool           `json:"enabled,omitempty"`
	AllowedActions AllowedActions  `json:"allowedActions"`
	UsedBy         *UsedBy         `json:"usedBy,omitempty"`
}

// resourceList is <Kind>List.
type resourceList struct {
	Items  []resource `json:"items"`
	Commit string     `json:"commit"`
}

// head returns the tree at the head of gitops.branch.
func (s *Server) head(r *http.Request) (*tree, error) {
	snap, err := s.d.Store.Head(r.Context())
	if err != nil {
		return nil, err
	}
	return newTree(snap)
}

// resource builds the representation of ref for the principal p.
func (s *Server) resource(p core.Principal, t *tree, ref core.ObjectRef) (resource, error) {
	o, so, ok := t.get(ref)
	if !ok {
		return resource{}, &errs.NotFoundError{Ref: ref}
	}
	flags := o.Flags()
	spec, err := t.apiSpec(ref.Kind, so, flags)
	if err != nil {
		return resource{}, err
	}
	res := resource{
		Kind:           Kind(ref.Kind),
		Metadata:       metadata(so, t.meta[ref]),
		Flags:          Flags{AdminEdit: flags.AdminEdit, AdminConnect: flags.AdminConnect},
		Spec:           spec,
		AllowedActions: s.allowedActions(p, t, o),
		UsedBy:         usedBy(t, ref),
	}
	if e, ok := so.SpecAny().(*v1alpha1.EndpointSpec); ok {
		var modes []Mode
		for _, m := range generator.Modes(e.Type) {
			modes = append(modes, Mode(m))
		}
		res.Modes = &modes
		res.Enabled = ptr(e.Internal || e.External)
	}
	return res, nil
}

// metadata is Metadata from the stored object and its git history.
func metadata(so storage.Object, m objectstore.GitMeta) Metadata {
	md := Metadata{Name: so.GetName(), Commit: string(m.LastCommit), SchemaVersion: so.GetSchemaVersion()}
	if md.SchemaVersion == "" {
		md.SchemaVersion = storage.SchemaV1Alpha1
	}
	if d := description(so.SpecAny()); d != "" {
		md.Description = ptr(d)
	}
	if m.CreatedBy != "" {
		md.CreatedBy = ptr(m.CreatedBy)
	}
	if !m.CreatedAt.IsZero() {
		md.CreatedAt = ptr(m.CreatedAt.UTC())
	}
	if m.UpdatedBy != "" {
		md.UpdatedBy = ptr(m.UpdatedBy)
	}
	if !m.UpdatedAt.IsZero() {
		md.UpdatedAt = ptr(m.UpdatedAt.UTC())
	}
	return md
}

// description returns spec.description of any kind's spec.
func description(spec any) string {
	data, err := json.Marshal(spec)
	if err != nil {
		return ""
	}
	var c v1alpha1.CommonSpec
	_ = json.Unmarshal(data, &c)
	return c.Description
}

// allowedActions are the UI affordances (docs/04 §4.2.2) in API form.
// denialHints are the reasons the PolicyEngine gives for a delete, which
// carry the adminEdit flag that also blocks update.
func (s *Server) allowedActions(p core.Principal, t *tree, o core.Object) AllowedActions {
	flags := authz.TargetFlags(t.g.Flags)
	a := s.d.Policy.AllowedActions(p, o, flags)
	out := AllowedActions{
		Update: a.Update, Delete: a.Delete, ChangeFlags: a.ChangeFlags,
		ChangeContainedLists: a.ChangeContainedLists, EditRelateFlags: a.EditRelateFlags,
		ProtectedAssociations: []AssociationRef{}, DenialHints: []Violation{},
	}
	for _, as := range a.ProtectedAssociations {
		out.ProtectedAssociations = append(out.ProtectedAssociations, associationRef(as))
	}
	if o.Ref().Kind == core.KindCredential {
		out.DisplayValue, out.WriteValue = ptr(a.DisplayValue), ptr(a.WriteValue)
	}
	if !a.Update || !a.Delete {
		d := s.d.Policy.AuthorizeChange(p, o, nil, flags)
		if p, ok := problemFor(&errs.ForbiddenError{Reasons: d.Reasons}); ok && p.Violations != nil {
			out.DenialHints = *p.Violations
		}
	}
	return out
}

// usedBy counts the objects holding a relationship to ref; for an Endpoint
// that is the subscribing Workers (api/openapi.yaml UsedBy). runtimeAgents
// is the number of Runtime Agents built from ref (Model) or served by it
// (Endpoint: the Runtime Agents of its subscribers).
func usedBy(t *tree, ref core.ObjectRef) *UsedBy {
	referrers := t.g.Referrers(ref)
	u := &UsedBy{Count: len(referrers)}
	switch ref.Kind {
	case core.KindModel:
		n := 0
		for _, w := range referrers {
			if w.Kind == core.KindWorker {
				n++
			}
		}
		u.RuntimeAgents = ptr(n)
	case core.KindEndpoint:
		n := 0
		for _, w := range t.g.Subscribers(ref.Name) {
			for _, c := range t.g.Contains(core.ObjectRef{Kind: core.KindWorker, Name: w}) {
				if c.Kind == core.KindModel {
					n++
				}
			}
		}
		u.RuntimeAgents = ptr(n)
	}
	return u
}

// list implements E3 for every kind: filters ?q= (substring of name or
// description, case-insensitive), ?usedBy=<kind>/<name> (objects that
// object holds a relationship to) and ?sort=name|updatedAt (updatedAt:
// most recent first).
func (s *Server) list(w http.ResponseWriter, r *http.Request, kind core.Kind, q *string, sortKey *SortKey, usedByRef *string) {
	t, err := s.head(r)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	var only map[core.ObjectRef]bool
	if usedByRef != nil {
		ref, ok := parseObjRef(*usedByRef)
		if !ok {
			s.writeError(w, r, &errs.ValidationError{Fields: []errs.FieldError{{Path: "usedBy", Code: "InvalidParameter", Message: "usedBy is <kind>/<name>"}}})
			return
		}
		only = map[core.ObjectRef]bool{}
		for _, c := range t.g.Contains(ref) {
			only[c] = true
		}
	}
	p := principal(r.Context())
	out := resourceList{Items: []resource{}, Commit: string(t.snap.Commit())}
	for _, o := range t.g.List(kind) {
		if only != nil && !only[o.Ref()] {
			continue
		}
		res, err := s.resource(p, t, o.Ref())
		if err != nil {
			s.writeError(w, r, err)
			return
		}
		if q != nil && *q != "" {
			needle := strings.ToLower(*q)
			d := ""
			if res.Metadata.Description != nil {
				d = *res.Metadata.Description
			}
			if !strings.Contains(strings.ToLower(res.Metadata.Name), needle) && !strings.Contains(strings.ToLower(d), needle) {
				continue
			}
		}
		out.Items = append(out.Items, res)
	}
	if sortKey != nil && *sortKey == "updatedAt" {
		sort.SliceStable(out.Items, func(i, j int) bool {
			a, b := out.Items[i].Metadata.UpdatedAt, out.Items[j].Metadata.UpdatedAt
			return a != nil && (b == nil || a.After(*b))
		})
	}
	w.Header().Set("X-ADC-Commit", out.Commit)
	writeJSON(w, http.StatusOK, out)
}

// parseObjRef parses <kind>/<name>; the kind is matched case-insensitively
// and may be plural (workers/review).
func parseObjRef(s string) (core.ObjectRef, bool) {
	k, name, ok := strings.Cut(s, "/")
	if !ok || name == "" {
		return core.ObjectRef{}, false
	}
	for _, kind := range storage.Kinds {
		if strings.EqualFold(k, string(kind)) || strings.EqualFold(k, storage.KindPlural(kind)) {
			return core.ObjectRef{Kind: kind, Name: name}, true
		}
	}
	return core.ObjectRef{}, false
}

// get implements E5 for every kind.
func (s *Server) get(w http.ResponseWriter, r *http.Request, kind core.Kind, name string) {
	t, err := s.head(r)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	res, err := s.resource(principal(r.Context()), t, core.ObjectRef{Kind: kind, Name: name})
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	w.Header().Set("X-ADC-Commit", string(t.snap.Commit()))
	writeJSON(w, http.StatusOK, res)
}

// referrers implements E9 for every kind: the objects that hold a
// relationship to it (for an Endpoint the subscribing Workers).
func (s *Server) referrers(w http.ResponseWriter, r *http.Request, kind core.Kind, name string) {
	t, err := s.head(r)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	ref := core.ObjectRef{Kind: kind, Name: name}
	if _, _, ok := t.get(ref); !ok {
		s.writeError(w, r, &errs.NotFoundError{Ref: ref})
		return
	}
	w.Header().Set("X-ADC-Commit", string(t.snap.Commit()))
	writeJSON(w, http.StatusOK, Referrers{Referrers: *objRefs(t.g.Referrers(ref))})
}
