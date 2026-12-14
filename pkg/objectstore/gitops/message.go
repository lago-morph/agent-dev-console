package gitops

import (
	"strings"

	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
)

// FormatMessage returns the commit message of docs/05 §8.3:
//
//	<verb> <kind>/<name> by <idp-subject>
//
//	<optional summary>
//
//	Console-Actor: <idp-subject>
//	Console-Change-Id: <change id>
//	Console-Action: <action>
//	Console-Trace-Id: <trace id>
//
// The kind is written in lower case ("update worker/review"). Without a Kind
// the subject is "<verb> <name> by <subject>", which gives the start-up
// commits "init console repository by console" (docs/05 §8.2) and
// "regenerate generated manifests by console" (§8.3). The trailers are
// written only when Action is set, and a trailer with an empty value is left
// out (the init commit has none; a start-up commit has no trace id).
func FormatMessage(m objectstore.CommitMessage) string {
	var b strings.Builder
	b.WriteString(m.Verb)
	b.WriteByte(' ')
	if m.Kind != "" {
		b.WriteString(strings.ToLower(m.Kind))
		b.WriteByte('/')
	}
	b.WriteString(m.Name)
	b.WriteString(" by ")
	b.WriteString(m.ActorSubject)
	b.WriteByte('\n')
	if s := strings.TrimSpace(m.Summary); s != "" {
		b.WriteByte('\n')
		b.WriteString(s)
		b.WriteByte('\n')
	}
	if m.Action != "" {
		b.WriteByte('\n')
		for _, t := range [][2]string{
			{TrailerActor, m.ActorSubject},
			{TrailerChangeID, m.ChangeID},
			{TrailerAction, m.Action},
			{TrailerTraceID, m.TraceID},
		} {
			if t[1] != "" {
				b.WriteString(t[0] + ": " + t[1] + "\n")
			}
		}
	}
	return b.String()
}

// The trailers of docs/05 §8.3.
const (
	TrailerActor    = "Console-Actor"
	TrailerChangeID = "Console-Change-Id"
	TrailerAction   = "Console-Action"
	TrailerTraceID  = "Console-Trace-Id"
)
