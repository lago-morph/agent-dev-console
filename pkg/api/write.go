package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/generator"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
	"github.com/lago-morph/agent-dev-console/pkg/storage/defaults"
	"github.com/lago-morph/agent-dev-console/pkg/storage/validate"
)

// Field error codes of the API's own checks. Codes of the other components
// are theirs (errs.Code*, generator.Code*).
const (
	CodeInvalidName       = "InvalidName"       // not a DNS label (FR-030, DM-INV-01)
	CodeFlagsMismatch     = "FlagsMismatch"     // spec.permissions differs from flags (docs/04 §4.3.1)
	CodeLabelsUnsupported = "LabelsUnsupported" // metadata.labels has nowhere to be stored (adc-b1y.md item 14)
	CodeRequired          = "Required"
)

// reservedNames are names an object of a kind cannot have: the Endpoint
// names of DM-INV-39 and the Model name providers, which E45 shadows (R0
// item 11).
var reservedNames = map[core.Kind][]string{
	core.KindEndpoint: {"healthz", "livez", "readyz", "metrics"},
	core.KindModel:    {"providers"},
}

var dnsLabel = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// writeRequest is <Kind>WriteRequest.
type writeRequest struct {
	Metadata struct {
		Name   string            `json:"name"`
		Labels map[string]string `json:"labels,omitempty"`
	} `json:"metadata"`
	Flags *Flags          `json:"flags,omitempty"`
	Spec  json.RawMessage `json:"spec"`
}

// decodeStrict decodes JSON into v, rejecting unknown fields (docs/04
// §3.2 step 2).
func decodeStrict(data []byte, v any, path string) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return &errs.ValidationError{Fields: []errs.FieldError{{Path: path, Code: errs.CodeInvalidSpec, Message: err.Error()}}}
	}
	if dec.More() {
		return &errs.ValidationError{Fields: []errs.FieldError{{Path: path, Code: errs.CodeInvalidSpec, Message: "trailing data after the JSON value"}}}
	}
	return nil
}

func readBody(r *http.Request) ([]byte, error) {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, &errs.ValidationError{Fields: []errs.FieldError{{Code: errs.CodeInvalidSpec, Message: "request body unreadable"}}}
	}
	return data, nil
}

// fieldErrors collects the field errors of several checks.
type fieldErrors []errs.FieldError

func (f *fieldErrors) add(path, code, format string, args ...any) {
	*f = append(*f, errs.FieldError{Path: path, Code: code, Message: fmt.Sprintf(format, args...)})
}

// addErr adds the fields of a *errs.ValidationError and returns nil, or
// returns any other error.
func (f *fieldErrors) addErr(err error) error {
	var v *errs.ValidationError
	if errors.As(err, &v) {
		*f = append(*f, v.Fields...)
		return nil
	}
	return err
}

func (f fieldErrors) err() error {
	if len(f) == 0 {
		return nil
	}
	return &errs.ValidationError{Fields: f}
}

// checkName checks a new or changed name (FR-030, DM-INV-01, DM-INV-39).
func checkName(f *fieldErrors, kind core.Kind, name string) {
	if len(name) > 63 || !dnsLabel.MatchString(name) {
		f.add("metadata.name", CodeInvalidName, "%q is not a DNS label of at most 63 characters", name)
	}
	for _, r := range reservedNames[kind] {
		if name == r {
			f.add("metadata.name", errs.CodeReservedName, "%q is reserved for %s objects", name, kind)
		}
	}
}

// spec turns the API spec of a write into the stored v1alpha1 spec:
// references by name become ids (a name not in t is ReferenceNotFound),
// spec.permissions is set to flags, the kind's create-time defaults and
// what the console keeps (Credential source and valueVersion, rule ids) are
// filled in. before is the stored spec of an update (nil on create).
func (s *Server) spec(f *fieldErrors, t *tree, kind core.Kind, id string, raw json.RawMessage, flags core.Flags, before any) any {
	if len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == "null" {
		f.add("spec", CodeRequired, "spec is required")
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		f.add("spec", errs.CodeInvalidSpec, "spec is not a JSON object: %v", err)
		return nil
	}
	for _, rp := range refPaths[kind] {
		walkRefs(m, rp.path, "spec", func(ref map[string]any, path string) {
			name, ok := ref["name"].(string)
			if !ok {
				f.add(path+".name", CodeRequired, "a reference needs a name")
				return
			}
			delete(ref, "name")
			refID, ok := t.g.IDOf(rp.kind, name)
			if !ok {
				f.add(path, generator.CodeReferenceNotFound, "%s %q does not exist", rp.kind, name)
			}
			ref["id"] = refID
		})
	}
	m["permissions"] = map[string]any{"adminEdit": flags.AdminEdit, "adminConnect": flags.AdminConnect}
	switch kind {
	case core.KindCredential:
		// source is set by the console (R0 item 8); valueVersion is read-only
		// and ignored in a write (R0 R-g).
		delete(m, "valueVersion")
		if c, ok := before.(*v1alpha1.CredentialSpec); ok {
			m["source"], m["valueVersion"] = c.Source, c.ValueVersion
		} else {
			// Created with its value (E4 on credentials, docs/04 §4.3.5).
			m["source"], m["valueVersion"] = v1alpha1.CredentialSource{RemoteRef: v1alpha1.CredentialRemoteRef{
				StoreRef: s.d.Secrets.StoreRef, Key: s.d.Secrets.RemoteKeyPrefix + "credentials/" + id}}, 1
		}
	case core.KindModel:
		dropEmptyFields(m)
	case core.KindConnection:
		assignRuleIDs(m)
		bindingDefaults(m)
	}
	if before == nil {
		// The configured create-time defaults (Helm defaults.<kind>, e.g.
		// Endpoint internal / external) where the request left them out
		// (docs/04 §3.2 step 4).
		if err := defaults.ApplyCreate(kind, m, s.d.KindDefaults); err != nil {
			f.add("spec", errs.CodeInvalidSpec, "%v", err)
		}
	}
	data, err := json.Marshal(m)
	if err != nil {
		f.add("spec", errs.CodeInvalidSpec, "%v", err)
		return nil
	}
	out := storage.NewSpec(kind)
	if err := f.addErr(decodeStrict(data, out, "spec")); err != nil {
		f.add("spec", errs.CodeInvalidSpec, "%v", err)
	}
	return out
}

// dropEmptyFields removes Model fields without a value: an unset field is
// not stored (docs/00 §19.4).
func dropEmptyFields(m map[string]any) {
	fields, ok := m["fields"].(map[string]any)
	if !ok {
		return
	}
	for k, v := range fields {
		if v == nil || v == "" {
			delete(fields, k)
		}
	}
	if len(fields) == 0 {
		delete(m, "fields")
	}
}

// assignRuleIDs gives every egress rule submitted without an id one that is
// unique within its origin (DM-INV-17, FR-206); submitted ids are kept.
func assignRuleIDs(m map[string]any) {
	egress, _ := m["egress"].(map[string]any)
	origins, _ := egress["origins"].([]any)
	for _, o := range origins {
		origin, _ := o.(map[string]any)
		rules, _ := origin["rules"].([]any)
		used := map[string]bool{}
		for _, r := range rules {
			if rule, ok := r.(map[string]any); ok {
				if id, ok := rule["id"].(string); ok {
					used[id] = true
				}
			}
		}
		n := 1
		for _, r := range rules {
			rule, ok := r.(map[string]any)
			if !ok {
				continue
			}
			if _, has := rule["id"]; has {
				continue
			}
			for used[fmt.Sprintf("r%d", n)] {
				n++
			}
			rule["id"] = fmt.Sprintf("r%d", n)
			used[rule["id"].(string)] = true
		}
	}
}

// bindingDefaults fills the schema defaults of a Connection's credential
// bindings (api/openapi.yaml CredentialBinding: in, name, format) where the
// request left them out: each origin's credential (docs/00 §31) and the
// legacy Connection-level one. The store's codec fills the same defaults on
// read.
func bindingDefaults(m map[string]any) {
	fill := func(b any) {
		binding, ok := b.(map[string]any)
		if !ok {
			return
		}
		for k, v := range map[string]string{"in": "header", "name": "Authorization", "format": "Bearer {{value}}"} {
			if _, has := binding[k]; !has {
				binding[k] = v
			}
		}
	}
	fill(m["credential"])
	egress, _ := m["egress"].(map[string]any)
	origins, _ := egress["origins"].([]any)
	for _, o := range origins {
		if origin, ok := o.(map[string]any); ok {
			fill(origin["credential"])
		}
	}
}

// newStableID returns a new stable id: a random lowercase UUID (docs/05 §2.0).
func newStableID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// effectiveFlags resolves the flags of a write: flags and spec.permissions
// must agree when both are given (docs/04 §4.3.1); omitted, they keep
// current (nil on create: the configured kind default, FR-011).
func (s *Server) effectiveFlags(f *fieldErrors, kind core.Kind, req writeRequest, current *core.Flags) core.Flags {
	var sp struct {
		Permissions *Flags `json:"permissions"`
	}
	_ = json.Unmarshal(req.Spec, &sp)
	switch {
	case req.Flags != nil && sp.Permissions != nil && *req.Flags != *sp.Permissions:
		f.add("spec.permissions", CodeFlagsMismatch, "spec.permissions differs from flags")
	case req.Flags != nil:
		return core.Flags{AdminEdit: req.Flags.AdminEdit, AdminConnect: req.Flags.AdminConnect}
	case sp.Permissions != nil:
		return core.Flags{AdminEdit: sp.Permissions.AdminEdit, AdminConnect: sp.Permissions.AdminConnect}
	case current != nil:
		return *current
	}
	return s.d.KindDefaults[kind].Permissions
}

// validateObject runs the kind's own rules (docs/05 §3 through
// pkg/storage/validate, and the codec's Encode / Decode, docs/04 §3.2 step
// 5), the transition rules of an update (before non-nil) and, for a Model,
// the model catalogue (DM-INV-41).
func (s *Server) validateObject(f *fieldErrors, rec *storage.Record, before storage.Object) error {
	*f = append(*f, validate.Object(rec)...)
	if before != nil {
		*f = append(*f, validate.Change(before, rec)...)
	}
	if len(*f) > 0 {
		return nil // the codec would report the same rules without codes
	}
	if s.d.Codec != nil {
		data, err := s.d.Codec.Encode(rec)
		if err == nil {
			_, err = s.d.Codec.Decode(data)
		}
		if err := f.addErr(err); err != nil {
			return err
		}
	}
	if m, ok := rec.Spec.(*v1alpha1.ModelSpec); ok && s.d.Models != nil {
		fields := map[string]any{}
		for k, v := range m.Fields {
			var x any
			dec := json.NewDecoder(bytes.NewReader(v.Raw))
			dec.UseNumber()
			if err := dec.Decode(&x); err == nil {
				fields[k] = x
			}
		}
		if err := f.addErr(s.d.Models.Check(string(m.Provider), m.ModelID, fields)); err != nil {
			return err
		}
	}
	return nil
}

// validateTree runs the cross-object validation of a tree (docs/04 §3.2
// step 5; docs/05 §7 through pkg/storage/validate: names unique, references,
// credential types, Runtime Agent ids) for the violations that involve the
// changed objects (changed[0] is the primary object, whose field paths are
// not prefixed), then returns the complete set of generated manifests.
func (s *Server) validateTree(ctx context.Context, f *fieldErrors, t *tree, changed ...core.ObjectRef) ([]core.Manifest, error) {
	if err := f.addErr(validate.Tree(t.objs, changed...)); err != nil {
		return nil, err
	}
	if len(*f) > 0 {
		f.documentedCodes()
		return nil, nil
	}
	gen, err := s.d.Generator.Generate(ctx, t)
	if err := f.addErr(err); err != nil {
		return nil, err
	}
	return gen, nil
}

// documentedCodes replaces the Runtime Agent id codes of pkg/storage/validate
// by the ones docs/04 §4.3.3 and docs/07 IT-API-50 name (the generator's).
func (f fieldErrors) documentedCodes() {
	for i := range f {
		switch f[i].Code {
		case validate.CodeRuntimeAgentIDTaken:
			f[i].Code = generator.CodeRuntimeAgentNameCollision
		case validate.CodeRuntimeAgentIDInvalid:
			f[i].Code = generator.CodeRuntimeAgentNameInvalid
		}
	}
}

// revalidate is Mutation.Revalidate for a create or update: the save
// validation on the merged tree (D-Q-47), for the changed objects (by their
// names after the change).
func (s *Server) revalidate(ctx context.Context, changed ...core.ObjectRef) func(objectstore.Snapshot) ([]core.Manifest, error) {
	return func(merged objectstore.Snapshot) ([]core.Manifest, error) {
		t, err := newTree(merged)
		if err != nil {
			return nil, err
		}
		var f fieldErrors
		gen, err := s.validateTree(ctx, &f, t, changed...)
		if err != nil {
			return nil, err
		}
		return gen, f.err()
	}
}

// authorize asks the PolicyEngine (docs/04 §3.2 step 6); flags of
// contained objects come from the tree after the change.
func (s *Server) authorize(p core.Principal, before, after core.Object, flags *tree) error {
	d := s.d.Policy.AuthorizeChange(p, before, after, authz.TargetFlags(flags.g.Flags))
	if !d.Allowed {
		return &errs.ForbiddenError{Reasons: d.Reasons}
	}
	return nil
}

// save is the Build of a create (beforeName "", the new object gets id) or
// an update: it checks the request against the tree at BaseCommit and
// returns the change set. patch, if set, is applied to the current
// representation first (E7).
func (s *Server) save(ctx context.Context, p core.Principal, kind core.Kind, beforeName, newID string, body []byte, patch bool) func(objectstore.Snapshot) (objectstore.ChangeSet, error) {
	return func(snap objectstore.Snapshot) (objectstore.ChangeSet, error) {
		var cs objectstore.ChangeSet
		t, err := newTree(snap)
		if err != nil {
			return cs, err
		}
		var (
			beforeView core.Object
			beforeRec  storage.Object
			current    *core.Flags
			beforeSpec any
			id         = newID
		)
		if beforeName != "" {
			ref := core.ObjectRef{Kind: kind, Name: beforeName}
			var ok bool
			if beforeView, beforeRec, ok = t.get(ref); !ok {
				return cs, &errs.NotFoundError{Ref: ref}
			}
			fl := beforeView.Flags()
			current, beforeSpec, id = &fl, beforeRec.SpecAny(), beforeRec.GetID()
			if patch {
				if body, err = t.patched(kind, beforeRec, fl, body); err != nil {
					return cs, err
				}
			}
		}
		var req writeRequest
		if err := decodeStrict(body, &req, ""); err != nil {
			return cs, err
		}
		var f fieldErrors
		name := req.Metadata.Name
		switch {
		case beforeName == "" && name == "":
			f.add("metadata.name", CodeRequired, "metadata.name is required")
		case beforeName == "" || name != beforeName:
			checkName(&f, kind, name)
		}
		if len(req.Metadata.Labels) > 0 {
			f.add("metadata.labels", CodeLabelsUnsupported, "labels are not stored")
		}
		if other, exists := t.g.IDOf(kind, name); exists && other != id {
			if beforeName == "" {
				return cs, &errs.AlreadyExistsError{Ref: core.ObjectRef{Kind: kind, Name: name}}
			}
			f.add("metadata.name", validate.CodeNameTaken, "%s %q already exists", kind, name)
		}
		flags := s.effectiveFlags(&f, kind, req, current)
		spec := s.spec(&f, t, kind, id, req.Spec, flags, beforeSpec)
		if len(f) > 0 {
			return cs, f.err()
		}
		rec := &storage.Record{Kind: kind, ID: id, Name: name, SchemaVersion: storage.SchemaV1Alpha1, Spec: spec}
		if err := s.validateObject(&f, rec, beforeRec); err != nil {
			return cs, err
		}
		if len(f) > 0 {
			return cs, f.err()
		}
		after := t.with(rec, nil)
		gen, err := s.validateTree(ctx, &f, after, core.ObjectRef{Kind: kind, Name: name})
		if err != nil {
			return cs, err
		}
		if len(f) > 0 {
			return cs, f.err() // 422 before 403 (docs/07 IT-PM-08)
		}
		afterObj, err := newObject(after.g, rec)
		if err != nil {
			return cs, err
		}
		var beforeObj core.Object
		if beforeView != nil {
			// The PolicyEngine compares objects with the same Ref; a rename is
			// decided as a change of the object under its new name.
			beforeObj = renamed(beforeView, beforeRec, t, name)
		}
		if err := s.authorize(p, beforeObj, afterObj, after); err != nil {
			return cs, err
		}
		cs.Upserts, cs.Generated = []core.Object{afterObj}, gen
		return cs, nil
	}
}

// renamed returns the before view of an object under name (itself when the
// name is unchanged).
func renamed(view core.Object, so storage.Object, t *tree, name string) core.Object {
	if view.Ref().Name == name {
		return view
	}
	r := &storage.Record{Kind: so.GetKind(), ID: so.GetID(), Name: name, SchemaVersion: so.GetSchemaVersion(), Spec: so.SpecAny()}
	moved := t.with(r, nil)
	v, _ := moved.g.Get(core.ObjectRef{Kind: r.Kind, Name: name})
	return v
}

// patched applies a JSON Merge Patch (RFC 7396; E7) to the current write
// representation {metadata: {name}, flags, spec} of an object.
func (t *tree) patched(kind core.Kind, so storage.Object, flags core.Flags, patch []byte) ([]byte, error) {
	spec, err := t.apiSpec(kind, so, flags)
	if err != nil {
		return nil, err
	}
	var specMap map[string]any
	if err := json.Unmarshal(spec, &specMap); err != nil {
		return nil, err
	}
	delete(specMap, "valueVersion")
	doc := map[string]any{
		"metadata": map[string]any{"name": so.GetName()},
		"flags":    map[string]any{"adminEdit": flags.AdminEdit, "adminConnect": flags.AdminConnect},
		"spec":     specMap,
	}
	var p any
	dec := json.NewDecoder(bytes.NewReader(patch))
	dec.UseNumber()
	if err := dec.Decode(&p); err != nil {
		return nil, &errs.ValidationError{Fields: []errs.FieldError{{Code: errs.CodeInvalidSpec, Message: "the merge patch is not JSON: " + err.Error()}}}
	}
	pm, ok := p.(map[string]any)
	if !ok {
		return nil, &errs.ValidationError{Fields: []errs.FieldError{{Code: errs.CodeInvalidSpec, Message: "the merge patch must be a JSON object"}}}
	}
	// A patch that sets only one of flags / spec.permissions must not trip
	// the check that they agree: the other one follows it.
	_, patchFlags := pm["flags"]
	patchPerm := false
	if ps, ok := pm["spec"].(map[string]any); ok {
		_, patchPerm = ps["permissions"]
	}
	switch {
	case patchPerm && !patchFlags:
		delete(doc, "flags")
	case patchFlags && !patchPerm:
		delete(specMap, "permissions")
	}
	return json.Marshal(mergePatch(doc, pm))
}

// mergePatch applies an RFC 7396 merge patch to target.
func mergePatch(target any, patch any) any {
	pm, ok := patch.(map[string]any)
	if !ok {
		return patch
	}
	tm, ok := target.(map[string]any)
	if !ok {
		tm = map[string]any{}
	}
	for k, v := range pm {
		if v == nil {
			delete(tm, k)
			continue
		}
		tm[k] = mergePatch(tm[k], v)
	}
	return tm
}

// remove is the Build of a delete (E8): authorization first (a user denied
// by adminEdit gets 403), then the in-use rule (409 inUse, every actor;
// docs/04 §4.3.5 E8).
func (s *Server) remove(ctx context.Context, p core.Principal, ref core.ObjectRef) func(objectstore.Snapshot) (objectstore.ChangeSet, error) {
	return func(snap objectstore.Snapshot) (objectstore.ChangeSet, error) {
		var cs objectstore.ChangeSet
		t, err := newTree(snap)
		if err != nil {
			return cs, err
		}
		view, _, ok := t.get(ref)
		if !ok {
			return cs, &errs.NotFoundError{Ref: ref}
		}
		after := t.with(nil, &ref)
		if err := s.authorize(p, view, nil, after); err != nil {
			return cs, err
		}
		if err := t.g.InUse(ref); err != nil {
			return cs, err
		}
		var f fieldErrors
		gen, err := s.validateTree(ctx, &f, after, ref)
		if err != nil {
			return cs, err
		}
		if err := f.err(); err != nil {
			return cs, err
		}
		cs.Deletes, cs.Generated = []core.ObjectRef{ref}, gen
		return cs, nil
	}
}

// revalidateDelete checks the in-use rule again on the merged tree (D-Q-47)
// and runs the save validation on it.
func (s *Server) revalidateDelete(ctx context.Context, ref core.ObjectRef) func(objectstore.Snapshot) ([]core.Manifest, error) {
	return func(merged objectstore.Snapshot) ([]core.Manifest, error) {
		t, err := newTree(merged)
		if err != nil {
			return nil, err
		}
		if err := t.g.InUse(ref); err != nil {
			return nil, err
		}
		var f fieldErrors
		gen, err := s.validateTree(ctx, &f, t, ref)
		if err != nil {
			return nil, err
		}
		return gen, f.err()
	}
}

// setFlags is the Build of E11: the object with new flags, decided by the
// PolicyEngine (flagsAdminOnly).
func (s *Server) setFlags(ctx context.Context, p core.Principal, ref core.ObjectRef, flags core.Flags) func(objectstore.Snapshot) (objectstore.ChangeSet, error) {
	return func(snap objectstore.Snapshot) (objectstore.ChangeSet, error) {
		var cs objectstore.ChangeSet
		t, err := newTree(snap)
		if err != nil {
			return cs, err
		}
		view, so, ok := t.get(ref)
		if !ok {
			return cs, &errs.NotFoundError{Ref: ref}
		}
		rec := &storage.Record{Kind: so.GetKind(), ID: so.GetID(), Name: so.GetName(), SchemaVersion: storage.SchemaV1Alpha1,
			Spec: copySpec(ref.Kind, so.SpecAny())}
		setPermissions(rec.Spec, flags)
		after := t.with(rec, nil)
		var f fieldErrors
		gen, err := s.validateTree(ctx, &f, after, ref)
		if err != nil {
			return cs, err
		}
		if err := f.err(); err != nil {
			return cs, err
		}
		afterObj, err := newObject(after.g, rec)
		if err != nil {
			return cs, err
		}
		if err := s.authorize(p, view, afterObj, after); err != nil {
			return cs, err
		}
		cs.Upserts, cs.Generated = []core.Object{afterObj}, gen
		return cs, nil
	}
}

// setPermissions writes both flags into a v1alpha1 spec.
func setPermissions(spec any, f core.Flags) {
	p := v1alpha1.Permissions{AdminEdit: ptr(f.AdminEdit), AdminConnect: ptr(f.AdminConnect)}
	switch s := spec.(type) {
	case *v1alpha1.WorkerSpec:
		s.Permissions = p
	case *v1alpha1.ModelSpec:
		s.Permissions = p
	case *v1alpha1.ConnectionSpec:
		s.Permissions = p
	case *v1alpha1.GitRepositorySpec:
		s.Permissions = p
	case *v1alpha1.PromptSpec:
		s.Permissions = p
	case *v1alpha1.CredentialSpec:
		s.Permissions = p
	case *v1alpha1.EndpointSpec:
		s.Permissions = p
	}
}

// flagsSummary is the commit message summary "flags: <flag> <old> -> <new>"
// (docs/04 §4.3.5 E11, UC-11 step 3), one entry per changed flag.
func flagsSummary(old, new core.Flags) string {
	var parts []string
	if old.AdminEdit != new.AdminEdit {
		parts = append(parts, fmt.Sprintf("adminEdit %t -> %t", old.AdminEdit, new.AdminEdit))
	}
	if old.AdminConnect != new.AdminConnect {
		parts = append(parts, fmt.Sprintf("adminConnect %t -> %t", old.AdminConnect, new.AdminConnect))
	}
	if len(parts) == 0 {
		return "flags: unchanged"
	}
	return "flags: " + strings.Join(parts, ", ")
}

// affectedWorkers are the Workers currently associated with ref: directly,
// or through an object that holds ref (a Credential's Models, Connections,
// GitRepositories and Endpoints).
func affectedWorkers(t *tree, ref core.ObjectRef) []string {
	set := map[string]bool{}
	var visit func(r core.ObjectRef, depth int)
	visit = func(r core.ObjectRef, depth int) {
		for _, x := range t.g.Referrers(r) {
			if x.Kind == core.KindWorker {
				set[x.Name] = true
			} else if depth == 0 {
				visit(x, 1)
			}
		}
	}
	visit(ref, 0)
	out := make([]string, 0, len(set))
	for w := range set {
		out = append(out, w)
	}
	sort.Strings(out)
	return out
}
