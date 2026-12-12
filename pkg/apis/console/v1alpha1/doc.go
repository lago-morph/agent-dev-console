// Package v1alpha1 holds the logical object model of the console: the Go
// types of docs/05 §2.2, §2.3 and §3. They are the same for every storage
// backend; with the MVP configmap backend <Kind>Spec is the content of
// spec.yaml (docs/05 §2.0) and the root type is the in-memory object the
// ObjectCodec produces (docs/05 §10.1).
//
// The types follow kubebuilder conventions. The +kubebuilder markers,
// including the XValidation (CEL) rules, are part of the logical schema: the
// JSON Schema of a kind is generated from them and the console evaluates the
// rules on save (docs/05 §2.5). CEL rules written against self.metadata.name
// apply to the console object name.
//
// Fields and types the docs mark Withdrawn are not part of v1alpha1; a
// manifest that contains one is rejected as InvalidSpec.
package v1alpha1
