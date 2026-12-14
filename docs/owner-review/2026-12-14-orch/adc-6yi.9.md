# adc-6yi.9 / adc-r6u.6: agent git commit identity (09 A-73)

The owner decided agents need a git commit identity (Review C item 5). Implementation choices:

1. **ACCEPTED: set by the clone template, not by environment variables.** The bead suggested
   `GIT_AUTHOR_*` / `GIT_COMMITTER_*` in the generated AgentTemplate env, but kagent v1alpha3
   `AgentTemplate` and `Agent` have no `env` (checked against the pinned CRDs in
   `pkg/runtime/kagent/kagenttest/crds`); only the single shared `Harness` has `spec.env`, which
   cannot carry a per-Worker name. Chosen: 09 A-73 option (a): the `git.<c>` section
   (06 §5.2, `pkg/prompt/templates/git.tmpl`) ends with
   `git -C <dir> config user.name "<worker>" && git -C <dir> config user.email "<worker>@noreply.invalid"`
   (new template variable `.WorkerName`). Repo-local config lives in `/data/workspace`, so it
   survives turns with the clone. If kagent gains per-agent env: move the two values to the
   AgentTemplate and drop the line (small: one template line, one generator field, goldens).
2. **ACCEPTED: email domain fixed `noreply.invalid`, no new Helm value** (same domain as the
   default `gitops.commitAuthor.email`). An operator who wants another address overrides
   `gitRepositories.cloneInstructionsTemplate`, which now has `.WorkerName`. So no C9 bead.
   Rework if a value is wanted: one `prompt.Config` field, one chart value, compose wiring.
