// Package validate holds the rules of one console object that the logical
// schema states (docs/05 §3, §7): the kubebuilder markers and CEL rules of
// the v1alpha1 types and the DM-INV rules that need no other object. They
// are Go code equivalent to the markers; there is no CEL engine in the MVP.
// The ObjectCodec runs Object on Decode; the console API runs it on save.
// Cross-object rules (references, unique names, Runtime Agent ids) are not
// here.
package validate

import (
	"fmt"
	"reflect"
	"regexp"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
)

var (
	// dnsLabelRE is a console name (DM-INV-01), at most 63 characters.
	dnsLabelRE = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
	idRE       = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	// secretNameRE / secretKeyRE are the SecretKeyRef markers (docs/05 §2.3).
	secretNameRE = regexp.MustCompile(`^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$`)
	secretKeyRE  = regexp.MustCompile(`^[-._a-zA-Z0-9]+$`)
	httpsRE      = regexp.MustCompile(`^https://\S+$`)
)

// ValidName reports whether s is a valid console name (DM-INV-01).
func ValidName(s string) bool { return len(s) <= 63 && dnsLabelRE.MatchString(s) }

// findings collects field errors.
type findings []errs.FieldError

func (f *findings) add(path, code, format string, args ...any) {
	*f = append(*f, errs.FieldError{Path: path, Code: code, Message: fmt.Sprintf(format, args...)})
}

// Object returns the violations of the per-object rules of obj, in a fixed
// order, or nil. Codes are the specific ones of package errs where the docs
// name one (e.g. ReservedName, CredentialRequired), otherwise InvalidSpec;
// paths are metadata.name or spec.<field>.
func Object(obj storage.Object) []errs.FieldError {
	var f findings
	if name := obj.GetName(); !ValidName(name) {
		f.add("metadata.name", errs.CodeInvalidSpec, "%q is not a DNS label of at most 63 characters (DM-INV-01)", name)
	}
	if want := storage.NewSpec(obj.GetKind()); want == nil || reflect.TypeOf(want) != reflect.TypeOf(obj.SpecAny()) {
		f.add("spec", errs.CodeInvalidSpec, "spec type %T does not belong to kind %s", obj.SpecAny(), obj.GetKind())
		return f
	}
	switch s := obj.SpecAny().(type) {
	case *v1alpha1.PromptSpec:
		prompt(&f, s)
	case *v1alpha1.CredentialSpec:
		credential(&f, s)
	case *v1alpha1.ModelSpec:
		model(&f, obj.GetName(), s)
	case *v1alpha1.EndpointSpec:
		endpoint(&f, obj.GetName(), s)
	case *v1alpha1.ConnectionSpec:
		connection(&f, s)
	case *v1alpha1.GitRepositorySpec:
		gitRepository(&f, s)
	case *v1alpha1.WorkerSpec:
		worker(&f, s)
	}
	if len(f) == 0 {
		return nil
	}
	return f
}

// Change returns the violations of the transition rules (CEL oldSelf rules)
// for an update from before to after of the same object.
func Change(before, after storage.Object) []errs.FieldError {
	var f findings
	if before.GetKind() == core.KindCredential && after.GetKind() == core.KindCredential {
		b, okB := before.SpecAny().(*v1alpha1.CredentialSpec)
		a, okA := after.SpecAny().(*v1alpha1.CredentialSpec)
		if okB && okA {
			if a.Type != b.Type {
				f.add("spec.type", errs.CodeInvalidSpec, "type is immutable")
			}
			if a.Source != b.Source {
				f.add("spec.source", errs.CodeInvalidSpec, "source is set by the console and immutable")
			}
		}
	}
	if len(f) == 0 {
		return nil
	}
	return f
}

func localRef(f *findings, path string, r *v1alpha1.LocalObjectRef) {
	if r != nil && !idRE.MatchString(r.ID) {
		f.add(path+".id", errs.CodeInvalidSpec, "%q is not an object id", r.ID)
	}
}

func secretRef(f *findings, path string, r *v1alpha1.SecretKeyRef) {
	if r == nil {
		return
	}
	if len(r.Name) > 253 || !secretNameRE.MatchString(r.Name) {
		f.add(path+".name", errs.CodeInvalidSpec, "%q is not a Secret name", r.Name)
	}
	if len(r.Key) > 253 || !secretKeyRE.MatchString(r.Key) {
		f.add(path+".key", errs.CodeInvalidSpec, "%q is not a Secret key", r.Key)
	}
}

// slot checks a credential slot that needs exactly one of credentialRef /
// secretRef (docs/00 §19.2, docs/05 §2.3). missing is the code when neither
// is set.
func slot(f *findings, prefix, missing string, cr *v1alpha1.LocalObjectRef, sr *v1alpha1.SecretKeyRef) {
	localRef(f, prefix+"credentialRef", cr)
	secretRef(f, prefix+"secretRef", sr)
	switch {
	case cr == nil && sr == nil:
		f.add(prefix+"credentialRef", missing, "exactly one of credentialRef or secretRef is required")
	case cr != nil && sr != nil:
		f.add(prefix+"secretRef", errs.CodeCredentialSlotInvalid, "exactly one of credentialRef or secretRef, not both")
	}
}

func enum[T ~string](f *findings, path string, v T, allowed ...T) {
	for _, a := range allowed {
		if v == a {
			return
		}
	}
	if v == "" {
		f.add(path, errs.CodeInvalidSpec, "required")
		return
	}
	f.add(path, errs.CodeInvalidSpec, "%q is not one of %v", v, allowed)
}

func pathIndex(path string, i int) string { return fmt.Sprintf("%s[%d]", path, i) }
