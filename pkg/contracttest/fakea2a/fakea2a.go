// Package fakea2a is an in-process stand-in for the upstream of the Inbound
// Auth Proxy (adc-ingress in front of the runtime's A2A 1.0 server; docs/07
// §1.2 "fake-a2a", docs/10 §2). It records every request as it arrived
// (method, raw request target, headers, body) and answers with scripted
// responses, including arbitrary statuses and server-sent events, so that a
// test can show what the proxy forwarded and that it passes answers through
// unchanged. It listens on a loopback port chosen by the system.
package fakea2a

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// Request is one request the server received.
type Request struct {
	Method string
	// Target is the request target exactly as sent (path and query,
	// undecoded).
	Target string
	Header http.Header
	Body   []byte
}

// Response is one scripted answer.
type Response struct {
	Status int // 0 = 200
	Header http.Header
	Body   []byte
	// Events, if set, are written after Body one by one, each flushed to the
	// client before the next (server-sent events; set the Content-Type in
	// Header).
	Events [][]byte
}

// Server is the recording upstream.
type Server struct {
	srv *httptest.Server

	mu       sync.Mutex
	requests []Request
	script   []Response
}

// New starts a server. It stops when the test ends.
func New(t testing.TB) *Server {
	t.Helper()
	s := &Server{}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.srv.Close)
	return s
}

// URL returns the base URL of the server.
func (s *Server) URL() string { return s.srv.URL }

// Script queues answers: each request takes the next one. A request that
// finds the queue empty gets 200 with an empty JSON-RPC result for the
// request's id.
func (s *Server) Script(responses ...Response) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.script = append(s.script, responses...)
}

// Requests returns the requests received so far, in order.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	s.requests = append(s.requests, Request{Method: r.Method, Target: r.RequestURI, Header: r.Header.Clone(), Body: body})
	var resp *Response
	if len(s.script) > 0 {
		resp = &s.script[0]
		s.script = s.script[1:]
	}
	s.mu.Unlock()

	if resp == nil {
		var call struct {
			ID json.RawMessage `json:"id"`
		}
		_ = json.Unmarshal(body, &call)
		if call.ID == nil {
			call.ID = json.RawMessage("null")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": call.ID, "result": map[string]any{}})
		return
	}
	for k, vs := range resp.Header {
		w.Header()[k] = append([]string(nil), vs...)
	}
	status := resp.Status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = w.Write(resp.Body)
	for _, e := range resp.Events {
		_, _ = w.Write(e)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	}
}
