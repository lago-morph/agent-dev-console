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

2. **Editing and unlocking a locked relationship (revised in adc-24f.3).**
   Step 2 (r8) says a locked association of `after` that matches no locked one of `before` is
   `flagsAdminOnly` (the user locked it); step 4 says a lost locked association is
   `adminRelate`. Editing a locked item in place (text, target, sending fields) hits both,
   but IT-PE-07 (i) and IT-PE-11 (a) expect one `adminRelate` reason; and clearing the lock
   (IT-PE-07 k) expects `flagsAdminOnly`, which step 4 alone does not give.
   Choice: a locked association of `after` in the same role (position) as a lost locked one
   is an edit of that relationship: `adminRelate` only. A lost locked association that is
   still there in the same role, same target and attrs, but unlocked, gets `adminRelate`
   (step 4) and `flagsAdminOnly` (the lock was cleared). A duplicate elsewhere in the chain
   does not count as the unlocked copy (IT-PE-07 h).
   If otherwise: two loops in `update` (`pkg/authz/engine.go`). Cost: small.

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
