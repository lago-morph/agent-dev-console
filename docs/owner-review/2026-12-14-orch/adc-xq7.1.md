# PromptRenderer input for the connections section (adc-xq7.1, for epic C4 adc-r6u): provisional decision, 2026-12-14

1. **`RenderInput.Connections` carries names only.** `04` §4.2.7 declares
   `Connections []string // for the egress-usage section`, but the section the renderer must
   produce (`06` §5.2, FR-102) lists for each attached Connection / GitRepository its
   description, the agent-facing base URL of every origin with the real origin, and the
   allowed methods/paths (or "any method, any path" for an origin without rules).
   Options: (a) change the field to `[]ConnectionInfo{Name, Description, Origins[]{BaseURL,
   Origin, Rules[]{Methods, Path}}}`, filled by the generator core; (b) keep `[]string` and
   give the renderer access to the tree (makes it impure and couples it to the store);
   (c) render the section outside the renderer (then `Rendered` no longer holds the whole
   prompt the API shows).
   Choice: (a). GitRepositories appear in the list too, with their one derived origin `git`
   and rules GET and POST on the path of their url (`06` §3.5; FR-102 "every attached
   Connection/GitRepository origin"), in Worker order (connections, then GitRepositories).
   Why: the renderer stays a pure function of its input (`04` §4.2.7 postcondition); the
   generator core already resolves these objects.
   If the owner picks otherwise: the field type and the generator core's builder change
   (C4 only; nothing else uses the field). Cost: small.
   Done by the C4 agent although `pkg/prompt/renderer.go` is an F0 contract file, because the
   F0 epic is closed and C13–C15 wait on C4.
