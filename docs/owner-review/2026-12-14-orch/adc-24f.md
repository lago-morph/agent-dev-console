# C3 Authentication and PolicyEngine (adc-24f): provisional decisions

Decisions taken while the owner was away (orchestrator brief). Each is cheap to change.

## PolicyEngine (adc-24f.1)

1. **What counts as an "add" for adminConnect (docs/04 §4.2.2 step 5).**
   Question: step 3 builds the diff by "Source+Role key", but chain items may move (FR-195).
   Taken literally, moving a Prompt with adminConnect from position 0 to 2 is a changed target
   at both positions, so a user could not reorder a chain holding such a Prompt.
   Options: (a) key by role (literal step 3); (b) key by role class and target, as a multiset
   (`promptChain[i]` is one class, every other role its own).
   Choice: (b). A changed target of `model` (etc.) is still an add of the new target; a second
   copy of the same Prompt in the chain is an add; moving is not.
   Why: `02` §5 makes reordering a matter of the Worker's adminEdit only (FR-195, `00` §20.17).
   If otherwise: one function (`connectReasons` in `pkg/authz/engine.go`). Cost: small.

2. **Editing the text of a locked inline chain item gives two reasons.**
   The locked item of `before` has no match (step 4, `adminRelate`) and the locked item of
   `after` matches no locked item of `before` (step 2 r8, `flagsAdminOnly`). Both follow the
   algorithm's text; the same holds for changing the sending fields of a locked credential.
   Option: report only `adminRelate` when a locked item is replaced in place.
   Choice: both, as written. If otherwise: one condition in `update`. Cost: small.

3. **`AuthorizeAction` with an action other than displayValue / writeValue.**
   docs/04 defines only those two (invoke withdrawn: denied with no reason).
   Choice: every other action is denied with no reason, for admin too (fail-safe; the API never
   sends one). If otherwise: one condition. Cost: none.

4. **`AllowedActions.DisplayValue` / `WriteValue` on an object that is not a Credential.**
   The engine compares no kind (IT-PE-31), so these follow `AuthorizeAction`: for a user, true
   iff adminEdit is unset. The UI shows them only for Credentials.
   If otherwise: the caller (C5) clears them for other kinds. Cost: none.

5. **Location of the permission-matrix fixture (adc-24f.3).**
   docs/10 §4 names `test/fixtures/policy/matrix.yaml`, which is C10's path (AGENTS.md).
   Choice: `pkg/authz/testdata/policy/` (owned by C3; Go's testdata convention).
   If otherwise: move the directory and one path in the test. Cost: none.
