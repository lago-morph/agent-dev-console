package configmap

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
	"github.com/lago-morph/agent-dev-console/pkg/storage/validate"
)

func invalid(code, path, format string, args ...any) *errs.ValidationError {
	return &errs.ValidationError{Fields: []errs.FieldError{{Path: path, Code: code, Message: fmt.Sprintf(format, args...)}}}
}

// Encode implements storage.ObjectCodec: the canonical envelope of docs/05
// §2.0 with keys in that order and spec.yaml as a block scalar whose keys are
// in Go struct order (docs/05 §8.1). Only kind, id, name and spec are read
// from obj, so server fields and status can never be written (IT-CODEC-02).
func (c *Codec) Encode(obj storage.Object) ([]byte, error) {
	kind := obj.GetKind()
	if !storage.IsKind(kind) {
		return nil, invalid(errs.CodeEnvelopeInvalid, "kind", "unknown kind %q", kind)
	}
	if !idRE.MatchString(obj.GetID()) {
		return nil, invalid(errs.CodeEnvelopeInvalid, "metadata.labels."+LabelID, "id %q is not a lowercase UUID", obj.GetID())
	}
	if obj.GetName() == "" {
		return nil, invalid(errs.CodeInvalidSpec, "metadata.name", "name is empty")
	}
	spec := obj.SpecAny()
	want := reflect.TypeOf(storage.NewSpec(kind))
	if t := reflect.TypeOf(spec); t != want && t != want.Elem() {
		return nil, invalid(errs.CodeInvalidSpec, "spec", "spec of a %s has type %v", kind, t)
	}
	spec, err := canonicalJSONFields(spec)
	if err != nil {
		return nil, invalid(errs.CodeInvalidSpec, "spec.fields", "%v", err)
	}
	specYAML, err := specToYAML(spec)
	if err != nil {
		return nil, invalid(errs.CodeInvalidSpec, "spec", "%v", err)
	}
	lower := storage.KindLower(kind)
	env := mapping(
		"apiVersion", scalar("v1"),
		"kind", scalar("ConfigMap"),
		"metadata", mapping(
			"name", scalar(lower+"."+obj.GetID()),
			"namespace", scalar(c.opts.Namespace),
			"labels", mapping(
				LabelManaged, scalar("true"),
				LabelKind, scalar(lower),
				LabelID, scalar(obj.GetID()),
				LabelName, scalar(obj.GetName()),
			),
			"annotations", mapping(
				AnnotationKind, scalar(string(kind)),
				AnnotationVersion, scalar(storage.SchemaV1Alpha1),
			),
		),
		"data", mapping(DataKey, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Style: yaml.LiteralStyle, Value: string(specYAML)}),
	)
	out, err := dump(env)
	if err != nil {
		return nil, invalid(errs.CodeEnvelopeInvalid, "", "%v", err)
	}
	return out, nil
}

// canonicalJSONFields returns a ModelSpec whose free JSON field values have
// sorted object keys, so equal values encode to equal bytes. Other specs are
// returned unchanged.
func canonicalJSONFields(spec any) (any, error) {
	var ms v1alpha1.ModelSpec
	switch s := spec.(type) {
	case *v1alpha1.ModelSpec:
		ms = *s
	case v1alpha1.ModelSpec:
		ms = s
	default:
		return spec, nil
	}
	if ms.Fields != nil {
		fields := make(map[string]apiextensionsv1.JSON, len(ms.Fields))
		for k, v := range ms.Fields {
			var x any
			d := json.NewDecoder(bytes.NewReader(v.Raw))
			d.UseNumber()
			if err := d.Decode(&x); err != nil {
				return nil, fmt.Errorf("field %s: %w", k, err)
			}
			raw, err := json.Marshal(x)
			if err != nil {
				return nil, err
			}
			fields[k] = apiextensionsv1.JSON{Raw: raw}
		}
		ms.Fields = fields
	}
	return &ms, nil
}

// specToYAML renders the spec as YAML with the keys in Go struct order (via
// encoding/json, which keeps struct order and sorts map keys).
func specToYAML(spec any) ([]byte, error) {
	j, err := json.Marshal(spec)
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(j, &doc); err != nil {
		return nil, err
	}
	restyle(&doc)
	return dump(&doc)
}

// restyle turns the flow style of JSON into block style and writes
// multi-line strings as literal block scalars.
func restyle(n *yaml.Node) {
	n.Style = 0
	if n.Kind == yaml.ScalarNode && n.Tag == "!!str" && strings.Contains(n.Value, "\n") {
		n.Style = yaml.LiteralStyle
	}
	for _, c := range n.Content {
		restyle(c)
	}
}

func dump(n *yaml.Node) ([]byte, error) {
	return yaml.Dump(n, yaml.WithV3Defaults(), yaml.WithIndent(2), yaml.WithLineWidth(-1))
}

func scalar(v string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v}
}

func mapping(kv ...any) *yaml.Node {
	n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	for i := 0; i < len(kv); i += 2 {
		n.Content = append(n.Content, scalar(kv[i].(string)), kv[i+1].(*yaml.Node))
	}
	return n
}

// Decode implements storage.ObjectCodec. Envelope violations (DM-INV-30,
// DM-INV-31) are EnvelopeInvalid naming the offending path; an unknown
// schema version is UnsupportedSchemaVersion; an unknown or withdrawn spec
// field or a type error is InvalidSpec naming the field (IT-CODEC-12).
// Defaults: a missing permission flag is read with the configured default of
// the kind (A-43), other fields with their schema defaults (applyDefaults).
func (c *Codec) Decode(manifest []byte) (storage.Object, error) {
	env := func(path, format string, args ...any) (storage.Object, error) {
		return nil, invalid(errs.CodeEnvelopeInvalid, path, format, args...)
	}
	if len(bytes.TrimSpace(manifest)) == 0 {
		return env("", "empty manifest")
	}
	var top any
	if err := yaml.Unmarshal(manifest, &top); err != nil {
		return env("", "not YAML: %v", err)
	}
	root, ok := top.(map[string]any)
	if !ok {
		return env("", "not a YAML mapping")
	}
	if p := unexpectedKey(root, "", "apiVersion", "kind", "metadata", "data"); p != "" {
		return env(p, "not allowed in a console object ConfigMap")
	}
	if root["apiVersion"] != "v1" || root["kind"] != "ConfigMap" {
		return env("kind", "not a v1 ConfigMap")
	}
	meta, ok := root["metadata"].(map[string]any)
	if !ok {
		return env("metadata", "missing")
	}
	if p := unexpectedKey(meta, "metadata.", "name", "namespace", "labels", "annotations"); p != "" {
		return env(p, "not allowed in a console object ConfigMap")
	}
	labels, err := stringMap(meta["labels"], "metadata.labels", LabelManaged, LabelKind, LabelID, LabelName)
	if err != nil {
		return nil, err
	}
	annotations, err := stringMap(meta["annotations"], "metadata.annotations", AnnotationKind, AnnotationVersion)
	if err != nil {
		return nil, err
	}
	if labels[LabelManaged] != "true" {
		return env("metadata.labels."+LabelManaged, `must be "true"`)
	}
	kind := core.Kind(annotations[AnnotationKind])
	if !storage.IsKind(kind) {
		return env("metadata.annotations."+AnnotationKind, "unknown kind %q", kind)
	}
	lower := storage.KindLower(kind)
	if labels[LabelKind] != lower {
		return env("metadata.labels."+LabelKind, "label %q does not agree with annotation %q", labels[LabelKind], kind)
	}
	id := labels[LabelID]
	if !idRE.MatchString(id) {
		return env("metadata.labels."+LabelID, "%q is not a lowercase UUID", id)
	}
	if meta["name"] != lower+"."+id {
		return env("metadata.name", "must be %s.%s", lower, id)
	}
	if meta["namespace"] != c.opts.Namespace {
		return env("metadata.namespace", "must be the console namespace %q", c.opts.Namespace)
	}
	name := labels[LabelName]
	if name == "" {
		return env("metadata.labels."+LabelName, "empty")
	}
	version := annotations[AnnotationVersion]
	if !slices.Contains(c.SupportedSchemaVersions(kind), version) {
		return nil, invalid(errs.CodeUnsupportedSchemaVersion, "metadata.annotations."+AnnotationVersion,
			"schema version %q of %s is not supported", version, kind)
	}
	data, ok := root["data"].(map[string]any)
	if !ok {
		return env("data", "missing")
	}
	if p := unexpectedKey(data, "data.", DataKey); p != "" {
		return env(p, "the only data key is %s", DataKey)
	}
	specText, ok := data[DataKey].(string)
	if !ok {
		return env("data."+DataKey, "missing or not a string")
	}

	spec, err := decodeSpec(kind, []byte(specText))
	if err != nil {
		return nil, err
	}
	c.applyDefaults(kind, spec)
	rec := &storage.Record{
		Kind: kind, ID: id, Name: name, SchemaVersion: version,
		Annotations: annotations, Spec: spec,
	}
	if fe := validate.Object(rec); len(fe) > 0 {
		return nil, asInvalidSpec(fe)
	}
	return rec, nil
}

// asInvalidSpec reports per-object rule violations with the Decode code
// InvalidSpec; a more specific code of the rule is kept at the start of the
// message (the console API calls validate.Object itself for the codes).
func asInvalidSpec(fe []errs.FieldError) *errs.ValidationError {
	out := make([]errs.FieldError, len(fe))
	for i, f := range fe {
		out[i] = errs.FieldError{Path: f.Path, Code: errs.CodeInvalidSpec, Message: f.Message}
		if f.Code != errs.CodeInvalidSpec {
			out[i].Message = f.Code + ": " + f.Message
		}
	}
	return &errs.ValidationError{Fields: out}
}

func unexpectedKey(m map[string]any, prefix string, allowed ...string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !slices.Contains(allowed, k) {
			return prefix + k
		}
	}
	return ""
}

// stringMap checks that v is a map of exactly the given keys with string
// values.
func stringMap(v any, path string, keys ...string) (map[string]string, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, invalid(errs.CodeEnvelopeInvalid, path, "missing")
	}
	if p := unexpectedKey(m, path+".", keys...); p != "" {
		return nil, invalid(errs.CodeEnvelopeInvalid, p, "not an envelope key")
	}
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		s, ok := m[k].(string)
		if !ok {
			return nil, invalid(errs.CodeEnvelopeInvalid, path+"."+k, "missing or not a string")
		}
		out[k] = s
	}
	return out, nil
}

// decodeSpec decodes spec.yaml strictly into the kind's spec type.
func decodeSpec(kind core.Kind, text []byte) (any, error) {
	spec := storage.NewSpec(kind)
	var raw any
	if err := yaml.Unmarshal(text, &raw); err != nil {
		return nil, invalid(errs.CodeInvalidSpec, "spec", "not YAML: %v", err)
	}
	if raw == nil {
		raw = map[string]any{}
	}
	if _, ok := raw.(map[string]any); !ok {
		return nil, invalid(errs.CodeInvalidSpec, "spec", "not a mapping")
	}
	if fe := unknownFields(reflect.TypeOf(spec).Elem(), raw, "spec"); len(fe) > 0 {
		return nil, &errs.ValidationError{Fields: fe}
	}
	j, err := json.Marshal(raw)
	if err != nil {
		return nil, invalid(errs.CodeInvalidSpec, "spec", "%v", err)
	}
	if err := json.Unmarshal(j, spec); err != nil {
		var te *json.UnmarshalTypeError
		if errors.As(err, &te) {
			return nil, invalid(errs.CodeInvalidSpec, "spec."+te.Field, "%s is not a valid %v", te.Value, te.Type)
		}
		return nil, invalid(errs.CodeInvalidSpec, "spec", "%v", err)
	}
	return spec, nil
}

var jsonUnmarshaler = reflect.TypeFor[json.Unmarshaler]()

// unknownFields lists the keys of v that the type t does not have, with
// their full paths. Values of the wrong shape are left to the type check.
func unknownFields(t reflect.Type, v any, path string) []errs.FieldError {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if reflect.PointerTo(t).Implements(jsonUnmarshaler) {
		return nil // opaque (e.g. apiextensionsv1.JSON)
	}
	var out []errs.FieldError
	switch t.Kind() {
	case reflect.Struct:
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		fields := jsonFields(t)
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			ft, ok := fields[k]
			if !ok {
				out = append(out, errs.FieldError{Path: path + "." + k, Code: errs.CodeInvalidSpec, Message: "unknown field"})
				continue
			}
			out = append(out, unknownFields(ft, m[k], path+"."+k)...)
		}
	case reflect.Slice:
		s, ok := v.([]any)
		if !ok {
			return nil
		}
		for i, e := range s {
			out = append(out, unknownFields(t.Elem(), e, fmt.Sprintf("%s[%d]", path, i))...)
		}
	case reflect.Map:
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		for k, e := range m {
			out = append(out, unknownFields(t.Elem(), e, path+"."+k)...)
		}
	}
	return out
}

// jsonFields maps the JSON names of a struct's fields to their types,
// flattening embedded structs without a JSON name (inline).
func jsonFields(t reflect.Type) map[string]reflect.Type {
	out := map[string]reflect.Type{}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if f.Anonymous && name == "" && f.Type.Kind() == reflect.Struct {
			for k, v := range jsonFields(f.Type) {
				out[k] = v
			}
			continue
		}
		if name == "" {
			name = f.Name
		}
		out[name] = f.Type
	}
	return out
}

// applyDefaults fills what Decode defaults (docs/04 §4.2.5): missing
// permission flags from the configured kind defaults (A-43, IT-CODEC-04) and
// the schema defaults (kubebuilder:default) of Credential valueVersion and of
// the Connection credential bindings' in, name and format (legacy and per
// origin). Nothing else.
func (c *Codec) applyDefaults(kind core.Kind, spec any) {
	d := c.opts.Flags[kind]
	p := permissionsOf(spec)
	if p.AdminEdit == nil {
		p.AdminEdit = ptr(d.AdminEdit)
	}
	if p.AdminConnect == nil {
		p.AdminConnect = ptr(d.AdminConnect)
	}
	switch s := spec.(type) {
	case *v1alpha1.CredentialSpec:
		if s.ValueVersion == 0 {
			s.ValueVersion = 1
		}
	case *v1alpha1.ConnectionSpec:
		// The kubebuilder:default markers of CredentialBinding (legacy and
		// per origin, docs/00 §31).
		bindingDefaults(s.Credential)
		for i := range s.Egress.Origins {
			bindingDefaults(s.Egress.Origins[i].Credential)
		}
	}
}

func bindingDefaults(b *v1alpha1.CredentialBinding) {
	if b == nil {
		return
	}
	if b.In == "" {
		b.In = "header"
	}
	if b.Name == "" {
		b.Name = "Authorization"
	}
	if b.Format == "" {
		b.Format = "Bearer {{value}}"
	}
}

func permissionsOf(spec any) *v1alpha1.Permissions {
	switch s := spec.(type) {
	case *v1alpha1.WorkerSpec:
		return &s.Permissions
	case *v1alpha1.ModelSpec:
		return &s.Permissions
	case *v1alpha1.ConnectionSpec:
		return &s.Permissions
	case *v1alpha1.GitRepositorySpec:
		return &s.Permissions
	case *v1alpha1.PromptSpec:
		return &s.Permissions
	case *v1alpha1.CredentialSpec:
		return &s.Permissions
	case *v1alpha1.EndpointSpec:
		return &s.Permissions
	}
	panic(fmt.Sprintf("configmap: no spec type %T", spec))
}

func ptr[T any](v T) *T { return &v }
