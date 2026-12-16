# adc-eye.9 — docs/04 §4.4 Backend contract points

From the research on adc-dqr.6 (shape and map), adc-eye.2/.3/.4 and adc-dqr.14 (per-point
facts) and `docs/00` §32.

1. ACCEPTED: The shape (`docs/04` §4.4.1): console-side input type from the generator core; one
   small Go interface returning `core.Manifest` with no cluster reads; one implementation package
   per backend wired only in `cmd/adc-console/compose.go`; one Helm values block, no
   backend-selector key until a second implementation exists (`storage.backend` stays, ADR-001);
   a contract suite plus goldens; an integration-guide chapter. Other choice: a plug-in registry
   or a selector key per point now; both are scope the docs do not ask for. Rework if changed:
   docs only today; the per-point beads build on it.
2. ACCEPTED: Points whose contract is only an upstream address or a hostname (DNS; the
   non-Gateway ingress path) get no Go interface; the research on adc-eye.2/.3/.4 found no Go
   change is needed to integrate another store, ingress or DNS provider. The shape says so
   instead of inventing interfaces for them.
3. ACCEPTED: Ingress and DNS are two rows of the map (the bead listed them as one entry), so the
   map has seven rows: runtime (fixed), secret store, ingress, DNS, inbound proxy routing table,
   storage backend, LLM routing.
4. ACCEPTED: LLM routing is documented only (`docs/04` §4.4.3, note in `docs/06` §3.2): a Model's
   `baseUrl` and credential slot point at the proxy. No code, no test in 0.2 (adc-dqr.9, 0.3).
5. ACCEPTED: `pkg/storage/doc.go` no longer calls the interfaces "runtime-neutral" (comment only).
