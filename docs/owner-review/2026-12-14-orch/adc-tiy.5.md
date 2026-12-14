# adc-tiy.5: stub-llm `#script:git` (provisional decisions, 2026-12-14)

The bead asked three owner questions. They were answered provisionally so the stub works; each
is a small change in `test/stubs/stub-llm/stub_llm.py` if the owner decides otherwise.

1. **Where the stub takes the clone URL and directory from.**
   Options: (a) the `git.<c>` section of the system prompt it receives; (b) arguments of the
   directive. Chosen: (a). The stub finds `## Git repository <gitrepository> (system-generated)`
   and runs its indented instructions exactly as rendered (`06` §5.2), so the check exercises
   the console's real output (header, clone URL, `cloneRoot`), which is what AC-GITREPO-15 tests.
   If (b): the stub builds the commands from arguments again (the old code, plus the header).
   Rework: about 20 lines and two smoke lines.
2. **Does push push HEAD to the named branch without a new commit?**
   Chosen: yes, `git -C <dir> push origin HEAD:refs/heads/<branch>` (as SP-21 g6 did); the
   branch is required. If a commit is wanted: add `git commit --allow-empty` before the push
   (needs a commit identity, which agents do not have yet: handover note 5a). Rework: one line.
3. **Clone and push in one agent call or two calls of one context?**
   Chosen: either works: `push` runs the clone instructions first (they fetch when a clone
   exists), then pushes. Rework if the owner wants push to fail without an earlier clone: drop
   the instructions from the push command (one line).
