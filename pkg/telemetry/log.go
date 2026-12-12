package telemetry

import (
	"context"
	"io"
	"log/slog"
	"regexp"

	"go.opentelemetry.io/otel/trace"
)

// secretKey matches the attribute keys that are never logged (FR-155;
// docs/04 §3.15).
var secretKey = regexp.MustCompile(`(?i)(secret|token|password|authorization|api[-_]?key|cookie|signature)`)

// NewLogHandler returns a slog handler that writes one JSON object per line
// to w. A record logged with a context that holds a span gets the top-level
// attributes trace_id and span_id, which replace top-level attributes of the
// same names. Attributes and groups whose key matches a
// secret-like name (secret, token, password, authorization, api key, cookie,
// signature; any case) are dropped. The match is on keys only: the message
// and the values under other keys are written as they are.
func NewLogHandler(w io.Writer) slog.Handler {
	return &logHandler{json: slog.NewJSONHandler(w, nil)}
}

// logHandler keeps the groups and attributes of WithGroup and WithAttrs
// itself, so that trace_id and span_id stay at the top level of the line and
// a group with a secret-like name is dropped with all its content.
type logHandler struct {
	json slog.Handler
	// scopes is the chain of WithGroup and WithAttrs calls, outermost first.
	scopes []logScope
}

// logScope is one WithGroup call (group set) or one WithAttrs call.
type logScope struct {
	group string
	attrs []slog.Attr
}

func (h *logHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.json.Enabled(ctx, level)
}

func (h *logHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	attrs = redact(attrs)
	if len(attrs) == 0 {
		return h
	}
	return h.with(logScope{attrs: attrs})
}

func (h *logHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	return h.with(logScope{group: name})
}

func (h *logHandler) with(s logScope) *logHandler {
	scopes := make([]logScope, len(h.scopes)+1)
	copy(scopes, h.scopes)
	scopes[len(h.scopes)] = s
	return &logHandler{json: h.json, scopes: scopes}
}

func (h *logHandler) Handle(ctx context.Context, r slog.Record) error {
	attrs := make([]slog.Attr, 0, r.NumAttrs())
	r.Attrs(func(a slog.Attr) bool {
		attrs = append(attrs, a)
		return true
	})
	attrs = redact(attrs)

	// Nest the record's attributes into the open groups, innermost first.
	for i := len(h.scopes) - 1; i >= 0; i-- {
		s := h.scopes[i]
		switch {
		case s.group == "":
			attrs = append(append([]slog.Attr{}, s.attrs...), attrs...)
		case secretKey.MatchString(s.group):
			attrs = nil
		case len(attrs) > 0:
			attrs = []slog.Attr{{Key: s.group, Value: slog.GroupValue(attrs...)}}
		}
	}

	out := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		out.AddAttrs(
			slog.String("trace_id", sc.TraceID().String()),
			slog.String("span_id", sc.SpanID().String()),
		)
		attrs = withoutTraceKeys(attrs)
	}
	out.AddAttrs(attrs...)
	return h.json.Handle(ctx, out)
}

// withoutTraceKeys returns the top-level attributes attrs without those named
// trace_id or span_id, so that the line has these keys once, with the span's
// values. A group with an empty key is written inline and is top level too.
func withoutTraceKeys(attrs []slog.Attr) []slog.Attr {
	kept := make([]slog.Attr, 0, len(attrs))
	for _, a := range attrs {
		if a.Key == "trace_id" || a.Key == "span_id" {
			continue
		}
		if a.Key == "" && a.Value.Kind() == slog.KindGroup {
			a.Value = slog.GroupValue(withoutTraceKeys(a.Value.Group())...)
		}
		kept = append(kept, a)
	}
	return kept
}

// redact returns attrs without the attributes whose key is secret-like, at
// any depth of nested groups.
func redact(attrs []slog.Attr) []slog.Attr {
	kept := make([]slog.Attr, 0, len(attrs))
	for _, a := range attrs {
		if secretKey.MatchString(a.Key) {
			continue
		}
		a.Value = a.Value.Resolve()
		if a.Value.Kind() == slog.KindGroup {
			a.Value = slog.GroupValue(redact(a.Value.Group())...)
		}
		kept = append(kept, a)
	}
	return kept
}
