package inbound

import "net/http"

// strippedHeaders are removed from every forwarded request, on every Endpoint
// type (docs/04 §3.17 step 5; FR-191, A-05; X-Share-Token per the A-50
// default, docs/owner-review/2026-12-14-orch/adc-w0t.md C-7). Authorization
// is also inbound.proxy.identityHeader, so a client-supplied identity is
// removed with it.
var strippedHeaders = []string{
	"Authorization",
	"Proxy-Authorization",
	"Cookie",
	"Webhook-Signature",
	"X-Hub-Signature-256",
	"X-Hub-Signature",
	"X-User-Id",
	"X-Forwarded-User",
	"X-Share-Token",
}

// StripFilter is the HeaderFilter of docs/04 §4.2.14. It deletes every
// occurrence of the stripped headers and keeps every other header unchanged:
// traceparent, baggage, A2A-Version, Content-Type, Accept, a webhook
// Endpoint's forwardHeaders, and (Q-62 default) forwarding headers as they
// arrived.
type StripFilter struct{}

var _ HeaderFilter = StripFilter{}

// Filter implements HeaderFilter.
func (StripFilter) Filter(out *http.Request, _ EndpointEntry) {
	for _, h := range strippedHeaders {
		out.Header.Del(h)
	}
}
