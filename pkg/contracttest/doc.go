// Package contracttest holds the shared contract suites of the F0 interfaces
// (bead adc-4jv; docs/07 §1.1, docs/10 §2). A suite is a function that takes
// a *testing.T and a constructor for the implementation under test. The real
// implementation and its fake both call it from their own tests, so a fake
// cannot drift from the contract:
//
//	func TestContract(t *testing.T) {
//		contracttest.CredentialStore(t, func(t *testing.T) credentials.CredentialStore { ... })
//	}
//
// The suites are skeletons. They carry the cases that follow directly from
// the interface contracts (docs/04 §4.1, §4.2; docs/05 §8, §10.1); the owning
// component epic adds the rest. Behaviour the docs leave open is not asserted.
//
// The fakes are in package fakes; the in-process test servers are in
// packages githttp (git smart HTTP), mockoidc (OIDC provider) and fakea2a
// (recording upstream of the Inbound Auth Proxy).
package contracttest
