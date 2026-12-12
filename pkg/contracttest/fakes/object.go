package fakes

import "github.com/lago-morph/agent-dev-console/pkg/core"

// Object is a plain core.Object for tests. It carries only what the
// kind-agnostic view needs; Content stands for the object's own fields.
type Object struct {
	Kind core.Kind
	Name string
	// ID is the stable id (docs/05 §2.0). The in-memory ObjectStore assigns
	// one on create if it is empty.
	ID          string
	Permissions core.Flags
	// Relations are the associations stored on this object; Source is set to
	// the object's Ref by Associations.
	Relations []core.Association
	Content   string
}

// Ref implements core.Object.
func (o *Object) Ref() core.ObjectRef { return core.ObjectRef{Kind: o.Kind, Name: o.Name} }

// Flags implements core.Object.
func (o *Object) Flags() core.Flags { return o.Permissions }

// GetID returns the stable id (the method name of storage.Object).
func (o *Object) GetID() string { return o.ID }

// Associations implements core.Object. It returns copies with Source set.
func (o *Object) Associations() []core.Association {
	out := make([]core.Association, len(o.Relations))
	for i, a := range o.Relations {
		out[i] = copyAssociation(a)
		out[i].Source = o.Ref()
	}
	return out
}

// DeepCopyObject implements core.Object.
func (o *Object) DeepCopyObject() core.Object {
	c := *o
	c.Relations = make([]core.Association, len(o.Relations))
	for i, a := range o.Relations {
		c.Relations[i] = copyAssociation(a)
	}
	return &c
}

func copyAssociation(a core.Association) core.Association {
	if a.Attrs != nil {
		attrs := make(map[string]string, len(a.Attrs))
		for k, v := range a.Attrs {
			attrs[k] = v
		}
		a.Attrs = attrs
	}
	return a
}
