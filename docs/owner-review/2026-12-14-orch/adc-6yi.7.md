# adc-6yi.7: RuntimeAdapter contract suite and worked example (provisional decisions)

1. ACCEPTED: docs/06 §9.1 showed the GitRepository in the `connections` prompt text as a
   `widgets-repo (git)` entry with a `Git URL` and "git clone/fetch/push"; the normative §5.2
   rule (origins and rule lists from Connection/GitRepository objects) and the code render it
   like a Connection (`Base URL …/git`, `Allowed: GET, POST /acme/widgets/…`). Chose: the code
   and §5.2; §9.1 now shows the generated text, and §9 says the golden file
   `pkg/runtime/kagent/testdata/worked-example.golden.yaml` is the current output. If the owner
   wants the `(git)` form: a small change in pkg/prompt (C4) plus a golden refresh.
2. ACCEPTED: §9.4 counts recomputed from the generated output (34 objects) and checked by
   `TestWorkedExample`; the previous text also had 4 credential policies and 4 Credentials,
   which were stale before A6 (now 2 and 5).
