package telemetry

import (
	"context"
	"net/url"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// queryFreeExporter exports spans without query strings (FR-155): a query
// string can hold a secret value, so the url.query attribute is dropped and
// url.full is cut down to scheme, host and path (no query, no userinfo).
type queryFreeExporter struct {
	sdktrace.SpanExporter
}

func (e queryFreeExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	out := make([]sdktrace.ReadOnlySpan, len(spans))
	for i, s := range spans {
		out[i] = queryFreeSpan{ReadOnlySpan: s}
	}
	return e.SpanExporter.ExportSpans(ctx, out)
}

// queryFreeSpan is a span whose attributes carry no query string.
type queryFreeSpan struct {
	sdktrace.ReadOnlySpan
}

func (s queryFreeSpan) Attributes() []attribute.KeyValue {
	attrs := s.ReadOnlySpan.Attributes()
	kept := make([]attribute.KeyValue, 0, len(attrs))
	for _, a := range attrs {
		switch a.Key {
		case "url.query":
			continue
		case "url.full":
			u, err := url.Parse(a.Value.AsString())
			if err != nil {
				continue
			}
			u.User, u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = nil, "", false, "", ""
			a = attribute.String("url.full", u.String())
		}
		kept = append(kept, a)
	}
	return kept
}
