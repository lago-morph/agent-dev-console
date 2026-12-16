package inbound

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/lago-morph/agent-dev-console/pkg/telemetry"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// HandlerConfig configures the handler of one side listener.
type HandlerConfig struct {
	// Side is the side this listener serves ("internal" or "external").
	Side string
	// Table returns the routing table in force; nil means none was loaded
	// yet (every request → 503).
	Table func() *Table
	// Secret returns the cached value of a credential Secret key, and false
	// if it is not cached (that Endpoint → 503).
	Secret func(SecretKey) ([]byte, bool)
	// Authenticators by Endpoint type (Authenticators()).
	Authenticators map[string]EndpointAuthenticator
	// Filter strips authentication and client identity headers.
	Filter HeaderFilter
	// Identity mints the identity JWT; its SubjectPrefix is replaced by the
	// table's identity.subjectPrefix per request.
	Identity JWTForwarder
	// Transport sends the forwarded request; nil means
	// http.DefaultTransport. The handler runs it in a client span
	// (telemetry.Transport).
	Transport http.RoundTripper
	// Streaming configures SSE responses (idle timeout, keep-alive).
	Streaming StreamConfig
	// Logger receives one line per request; nil means slog.Default().
	Logger *slog.Logger
	// PRFilter evaluates the GitRepository filters of a webhook route
	// (Route.Filters, bead adc-eye.1); the zero value calls the real
	// provider APIs.
	PRFilter PRFilter
}

// NewHandler returns the request handler of one side listener: the steps of
// docs/04 §3.17 in their fixed order — 404 (no agent address, unknown,
// disabled or side-not-enabled Endpoint), 401 (authentication), 404 (no
// route) — then forwarding of /<e>/<a><rest>?<query> byte for byte to the
// table's upstream, with the body unchanged, the authentication and client
// identity headers stripped, one identity JWT added and the response streamed
// back unbuffered. The proxy reads a body in full only to verify a webhook
// signature; it parses one only on a route with GitRepository filters
// (Route.Filters, bead adc-eye.1), after the signature was verified.
func NewHandler(cfg HandlerConfig) http.Handler {
	h := &handler{cfg: cfg}
	if h.cfg.Logger == nil {
		h.cfg.Logger = slog.Default()
	}
	h.proxy = &httputil.ReverseProxy{
		Rewrite:       h.rewrite,
		Transport:     telemetry.Transport(spanURLTransport{base: cfg.Transport}),
		FlushInterval: -1, // flush every write: SSE is never buffered
		ModifyResponse: func(res *http.Response) error {
			h.cfg.Streaming.wrapStream(res)
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			h.cfg.Logger.WarnContext(r.Context(), "inbound: upstream unreachable", "error", err.Error())
			writeProblem(w, r, problemUnavailable)
		},
	}
	return h
}

type handler struct {
	cfg   HandlerConfig
	proxy *httputil.ReverseProxy
}

// outcome is what one request resulted in, for the log line.
type outcome struct {
	endpoint, runtimeAgent, result, reason string
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	o := h.serve(w, r)
	span := trace.SpanFromContext(r.Context())
	attrs := []any{"side", h.cfg.Side, "outcome", o.result}
	if o.endpoint != "" {
		// FR-192, NFR-050: every call is attributed to its Endpoint.
		span.SetAttributes(attribute.String("adc.endpoint", o.endpoint))
		attrs = append(attrs, "endpoint", o.endpoint)
	}
	if o.runtimeAgent != "" {
		span.SetAttributes(attribute.String("adc.runtime_agent", o.runtimeAgent))
		attrs = append(attrs, "runtime_agent", o.runtimeAgent)
	}
	if o.reason != "" {
		attrs = append(attrs, "reason", o.reason)
	}
	h.cfg.Logger.InfoContext(r.Context(), "inbound request", attrs...)
}

func (h *handler) serve(w http.ResponseWriter, r *http.Request) outcome {
	tab := h.cfg.Table()
	if tab == nil {
		writeProblem(w, r, problemUnavailable)
		return outcome{result: "no_table"}
	}

	// Step 1: the agent address.
	base, ok := tab.BasePath(h.cfg.Side)
	if !ok {
		writeProblem(w, r, problemNotFound)
		return outcome{result: "not_found"}
	}
	target, ok := SplitTarget(r.RequestURI, base)
	if !ok {
		writeProblem(w, r, problemNotFound)
		return outcome{result: "not_found"}
	}
	// Step 2: an Endpoint enabled on this side.
	e, ok := tab.Endpoint(h.cfg.Side, target.Endpoint)
	if !ok {
		writeProblem(w, r, problemNotFound)
		return outcome{result: "not_found"}
	}
	o := outcome{endpoint: e.Name}

	// Step 4a: authentication.
	var secret []byte
	if e.Credential != nil {
		secret, ok = h.cfg.Secret(*e.Credential)
		if !ok {
			writeProblem(w, r, problemUnavailable)
			o.result, o.reason = "unavailable", ReasonSecretUnavailable
			return o
		}
	}
	var rawBody []byte
	if e.Type == TypeWebhook {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			writeProblem(w, r, problemUnavailable)
			o.result, o.reason = "unavailable", "body_read"
			return o
		}
		rawBody = b
		r.Body = io.NopCloser(bytes.NewReader(b))
	}
	auth, ok := h.cfg.Authenticators[e.Type]
	if !ok {
		writeProblem(w, r, problemUnavailable)
		o.result, o.reason = "unavailable", "no_authenticator"
		return o
	}
	if res := auth.Authenticate(r.Context(), *e, secret, r, rawBody); !res.OK {
		if res.Reason == ReasonSecretUnavailable {
			writeProblem(w, r, problemUnavailable)
			o.result, o.reason = "unavailable", res.Reason
			return o
		}
		writeProblem(w, r, problemUnauthenticated)
		o.result, o.reason = "unauthenticated", res.Reason
		return o
	}

	// Step 4b: the subscription.
	route, ok := tab.Route(e.Name, target.RuntimeAgent)
	if !ok {
		writeProblem(w, r, problemNotFound)
		o.result = "not_found"
		return o
	}
	o.runtimeAgent = route.RuntimeAgent

	// adc-eye.1: a Worker's GitRepository path filter. Only after the
	// signature was verified; only webhook Endpoints carry Filters.
	if len(route.Filters) > 0 && e.Type == TypeWebhook {
		d, err := h.cfg.PRFilter.Decide(r.Context(), route.Filters, r.Header, rawBody, h.cfg.Secret)
		if err != nil {
			h.cfg.Logger.WarnContext(r.Context(), "inbound: pull request filter failed",
				"endpoint", e.Name, "runtime_agent", route.RuntimeAgent, "repository", d.Repository, "error", err.Error())
			writeProblem(w, r, problemFilterLookup)
			o.result, o.reason = "filter_error", "filter_lookup"
			return o
		}
		if !d.Forward {
			writeFiltered(w, d.Reason)
			o.result, o.reason = "filtered", d.Reason
			return o
		}
	}

	// Step 5: forward.
	out := r.Clone(r.Context())
	out.Body = r.Body
	h.cfg.Filter.Filter(out, *e)
	fw := h.cfg.Identity
	fw.SubjectPrefix = tab.SubjectPrefix
	if err := fw.Forward(out, e.Name); err != nil {
		writeProblem(w, r, problemUnavailable)
		o.result, o.reason = "unavailable", "identity"
		return o
	}
	out.URL = upstreamURL(tab.Upstream, route.UpstreamPath+target.Rest, target)
	// The request body is forwarded while the response streams back. In
	// its default mode the HTTP/1.x server closes a request body that is
	// not yet at EOF when the response header is written; the Transport,
	// still reading that body, then closes the upstream connection and the
	// stream is cut. Full duplex keeps the body open. HTTP/2 is always full
	// duplex (ErrNotSupported there is harmless).
	_ = http.NewResponseController(w).EnableFullDuplex()
	st := &streamState{}
	h.proxy.ServeHTTP(w, out.WithContext(withStreamState(out.Context(), st)))
	o.result = "forwarded"
	if st.idleClosed {
		o.reason = "stream_idle_timeout"
	}
	return o
}

// upstreamURL is the forwarded request's URL. The path is carried in Opaque
// so that it is sent exactly as received (no decoding or re-encoding); the
// query likewise.
func upstreamURL(up *url.URL, path string, t Target) *url.URL {
	return &url.URL{
		Scheme:     up.Scheme,
		Host:       up.Host,
		Opaque:     strings.TrimSuffix(up.EscapedPath(), "/") + path,
		RawQuery:   t.RawQuery,
		ForceQuery: t.HasQuery && t.RawQuery == "",
	}
}

// rewrite runs inside the ReverseProxy on the request prepared by serve.
// The ReverseProxy removed the forwarding headers from Out; they are passed
// on as they arrived (Q-62 default: none trusted, none changed).
func (h *handler) rewrite(pr *httputil.ProxyRequest) {
	pr.Out.URL = pr.In.URL
	pr.Out.Host = ""
	for _, k := range []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto"} {
		if v, ok := pr.In.Header[k]; ok {
			pr.Out.Header[k] = v
		}
	}
}

// spanURLTransport runs inside the client span of telemetry.Transport and
// sets its url.full to the absolute URL the request is sent to. The
// forwarded URL carries its path in Opaque (sent verbatim), which the
// instrumentation renders without the host ("http:/<e>/<a>..."). Exported
// spans still lose the query (pkg/telemetry, FR-155).
type spanURLTransport struct {
	base http.RoundTripper
}

func (t spanURLTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if span := trace.SpanFromContext(req.Context()); span.IsRecording() && req.URL.Opaque != "" {
		full := req.URL.Scheme + "://" + req.URL.Host + req.URL.Opaque
		if req.URL.RawQuery != "" || req.URL.ForceQuery {
			full += "?" + req.URL.RawQuery
		}
		span.SetAttributes(attribute.String("url.full", full))
	}
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(req)
}
