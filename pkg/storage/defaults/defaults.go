// Package defaults reads the per-kind defaults of the Helm values
// (defaults.<kind>, docs/05 §2.2.1, docs/04 §9.1, ADR-011) and applies them
// on create (docs/04 §3.2 step 4). The permission flags are the
// authz.KindDefaults the PolicyEngine and the codec use (DM-INV-07,
// DM-INV-10, A-43); the kind's other create-time defaults (Endpoint
// internal / external) are a fragment of the kind's spec. No default is
// hard-coded: every value comes from the configuration (the chart ships
// them). There is no adminRelate default (docs/00 §20.1).
package defaults

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
)

// otherKeys are the spec keys a kind may have a create-time default for,
// with their JSON type (the kind's spec schema fragment, docs/05 §3.8).
var otherKeys = map[core.Kind]map[string]string{
	core.KindEndpoint: {"internal": "boolean", "external": "boolean"},
}

// Parse validates the Helm defaults block (the value of the key defaults,
// decoded from the console configuration) and returns the per-kind
// defaults. Every console kind must be present with both permission flags
// (the chart ships all of them); every key must name a console kind
// (lowercase, as the envelope label); permissions.* are booleans; other
// entries must be keys of the kind's spec with a value of their type. Each
// error names the Helm key; all are reported.
func Parse(values map[string]any) (authz.KindDefaults, error) {
	var problems []string
	fail := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	out := authz.KindDefaults{}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		kind, ok := storage.KindFromLower(k)
		if !ok {
			fail("defaults.%s: not a console kind", k)
			continue
		}
		entry, ok := values[k].(map[string]any)
		if !ok {
			fail("defaults.%s: must be a map", k)
			continue
		}
		var kd authz.KindDefault
		other := map[string]any{}
		for _, ek := range sortedKeys(entry) {
			v := entry[ek]
			key := "defaults." + k + "." + ek
			if ek == "permissions" {
				p, ok := v.(map[string]any)
				if !ok {
					fail("%s: must be a map with adminEdit and adminConnect", key)
					continue
				}
				kd.Permissions = permissions(key, p, fail)
				continue
			}
			typ, known := otherKeys[kind][ek]
			if !known {
				fail("%s: no such default for kind %s", key, kind)
				continue
			}
			if !hasType(v, typ) {
				fail("%s: must be a %s, got %T", key, typ, v)
				continue
			}
			other[ek] = v
		}
		if _, ok := entry["permissions"]; !ok {
			fail("defaults.%s.permissions: missing", k)
		}
		if len(other) > 0 {
			raw, err := json.Marshal(other)
			if err != nil {
				fail("defaults.%s: %v", k, err)
				continue
			}
			kd.Other = raw
		}
		out[kind] = kd
	}
	for _, kind := range storage.Kinds {
		if _, ok := values[storage.KindLower(kind)]; !ok {
			fail("defaults.%s: missing", storage.KindLower(kind))
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		errsList := make([]error, len(problems))
		for i, p := range problems {
			errsList[i] = errors.New(p)
		}
		return nil, errors.Join(errsList...)
	}
	return out, nil
}

func permissions(key string, p map[string]any, fail func(string, ...any)) core.Flags {
	var f core.Flags
	for _, pk := range sortedKeys(p) {
		b, isBool := p[pk].(bool)
		switch {
		case pk != "adminEdit" && pk != "adminConnect":
			fail("%s.%s: unknown flag (only adminEdit and adminConnect; adminRelate has no default)", key, pk)
		case !isBool:
			fail("%s.%s: must be a boolean, got %T", key, pk, p[pk])
		case pk == "adminEdit":
			f.AdminEdit = b
		default:
			f.AdminConnect = b
		}
	}
	for _, pk := range []string{"adminEdit", "adminConnect"} {
		if _, present := p[pk]; !present {
			fail("%s.%s: missing", key, pk)
		}
	}
	return f
}

func hasType(v any, typ string) bool {
	switch typ {
	case "boolean":
		_, ok := v.(bool)
		return ok
	}
	return false
}

func sortedKeys(m map[string]any) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// Flags returns the permission defaults per kind, as the configmap codec
// takes them to fill a flag a stored manifest lacks (A-43).
func Flags(d authz.KindDefaults) map[core.Kind]core.Flags {
	out := make(map[core.Kind]core.Flags, len(d))
	for k, kd := range d {
		out[k] = kd.Permissions
	}
	return out
}

// ApplyCreate applies the create-time defaults of kind to spec, the JSON
// object of a new object's spec (docs/04 §3.2 step 4): both permission
// flags are written explicitly where absent (docs/05 §2.2), and each other
// default of the kind (Endpoint internal / external) where its key is
// absent. Values present in spec are kept. adminRelate is never written.
func ApplyCreate(kind core.Kind, spec map[string]any, d authz.KindDefaults) error {
	kd, ok := d[kind]
	if !ok {
		return fmt.Errorf("defaults: no defaults for kind %s", kind)
	}
	var perms map[string]any
	switch p := spec["permissions"].(type) {
	case nil:
		perms = map[string]any{}
		spec["permissions"] = perms
	case map[string]any:
		perms = p
	default:
		return fmt.Errorf("defaults: spec.permissions is a %T, not an object", p)
	}
	if _, ok := perms["adminEdit"]; !ok {
		perms["adminEdit"] = kd.Permissions.AdminEdit
	}
	if _, ok := perms["adminConnect"]; !ok {
		perms["adminConnect"] = kd.Permissions.AdminConnect
	}
	if len(kd.Other) == 0 {
		return nil
	}
	var other map[string]any
	if err := json.Unmarshal(kd.Other, &other); err != nil {
		return fmt.Errorf("defaults: kind %s: %v", kind, err)
	}
	for k, v := range other {
		if _, ok := spec[k]; !ok {
			spec[k] = v
		}
	}
	return nil
}
