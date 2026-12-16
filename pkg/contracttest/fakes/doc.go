// Package fakes holds the in-process fakes of the F0 interfaces that the
// component epics build against before the real implementations land (bead
// adc-4jv): an in-memory ObjectStore, a CredentialStore, a RuntimeAdapter, a
// SecretStore and a permissive PolicyEngine stub. ObjectStore,
// CredentialStore, RuntimeAdapter and SecretStore run the shared suites of
// package contracttest, so they cannot drift from the real implementations
// (docs/07 §1.1, docs/10 §2).
//
// The fakes are for tests only. They have no fault injection.
package fakes
