package inbound

import (
	"encoding/json"
	"net/http"

	"go.opentelemetry.io/otel/trace"
)

// problem is one entry of the proxy error model (docs/04 §4.3.5): problem
// documents with the members type, title, status and traceId only.
type problem struct {
	name   string
	title  string
	status int
}

var (
	problemNotFound        = problem{"notFound", "Not Found", http.StatusNotFound}
	problemUnauthenticated = problem{"unauthenticated", "Unauthenticated", http.StatusUnauthorized}
	problemUnavailable     = problem{"unavailable", "Service Unavailable", http.StatusServiceUnavailable}
	// problemFilterLookup: the changed files of a pull request could not be
	// listed from the provider API (adc-eye.1).
	problemFilterLookup = problem{"filterLookup", "Bad Gateway", http.StatusBadGateway}
)

// writeFiltered acknowledges a webhook delivery that a route's GitRepository
// filter does not pass (adc-eye.1): 202, nothing forwarded.
func writeFiltered(w http.ResponseWriter, reason string) {
	body, _ := json.Marshal(struct {
		Forwarded bool   `json:"forwarded"`
		Reason    string `json:"reason"`
	}{false, reason})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_, _ = w.Write(body)
}

// ProblemTypeBase is the prefix of the problem type URIs.
const ProblemTypeBase = "https://adc.dev/problems/proxy/"

// writeProblem answers with p. The body is identical for every request with
// the same problem except traceId (FR-179: unknown and unrouted targets look
// the same).
func writeProblem(w http.ResponseWriter, r *http.Request, p problem) {
	traceID := ""
	if sc := trace.SpanContextFromContext(r.Context()); sc.HasTraceID() {
		traceID = sc.TraceID().String()
	}
	body, _ := json.Marshal(struct {
		Type    string `json:"type"`
		Title   string `json:"title"`
		Status  int    `json:"status"`
		TraceID string `json:"traceId"`
	}{ProblemTypeBase + p.name, p.title, p.status, traceID})
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.status)
	_, _ = w.Write(body)
}
