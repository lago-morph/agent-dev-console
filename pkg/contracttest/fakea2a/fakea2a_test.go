package fakea2a_test

import (
	"bufio"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/contracttest/fakea2a"
)

func do(t *testing.T, method, url, body string, header http.Header) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header[k] = v
	}
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func readAll(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRecordsTheRequestAsItArrived(t *testing.T) {
	s := fakea2a.New(t)
	const target = "/api/review-alpha/a%2Fb/x;y?q=a%20b&q=c&empty="
	resp := do(t, http.MethodPost, s.URL()+target, `{"jsonrpc":"2.0","id":7,"method":"SendMessage"}`,
		http.Header{"Authorization": {"Bearer jwt"}, "A2a-Version": {"1.0"}})
	if body := readAll(t, resp); resp.StatusCode != http.StatusOK || !strings.Contains(body, `"id":7`) || !strings.Contains(body, `"result"`) {
		t.Errorf("unscripted answer = %d %s, want 200 with a JSON-RPC result for id 7", resp.StatusCode, body)
	}
	got := s.Requests()
	if len(got) != 1 {
		t.Fatalf("recorded %d requests, want 1", len(got))
	}
	r := got[0]
	if r.Method != http.MethodPost || r.Target != target {
		t.Errorf("recorded %s %s, want POST %s", r.Method, r.Target, target)
	}
	if r.Header.Get("Authorization") != "Bearer jwt" || r.Header.Get("A2A-Version") != "1.0" {
		t.Errorf("recorded headers = %v", r.Header)
	}
	if string(r.Body) != `{"jsonrpc":"2.0","id":7,"method":"SendMessage"}` {
		t.Errorf("recorded body = %s", r.Body)
	}
}

func TestScriptedAnswersInOrder(t *testing.T) {
	s := fakea2a.New(t)
	s.Script(
		fakea2a.Response{Status: http.StatusAccepted, Header: http.Header{"Content-Type": {"application/json"}}, Body: []byte(`{"taskId":"t"}`)},
		fakea2a.Response{Status: http.StatusTooManyRequests, Header: http.Header{"Retry-After": {"30"}}},
		fakea2a.Response{Body: []byte("plain")},
	)
	resp := do(t, http.MethodPost, s.URL()+"/hook/review-alpha", "x", nil)
	if body := readAll(t, resp); resp.StatusCode != http.StatusAccepted || body != `{"taskId":"t"}` || resp.Header.Get("Content-Type") != "application/json" {
		t.Errorf("first answer = %d %q %v", resp.StatusCode, body, resp.Header)
	}
	resp = do(t, http.MethodGet, s.URL()+"/api/review-alpha", "", nil)
	if body := readAll(t, resp); resp.StatusCode != http.StatusTooManyRequests || resp.Header.Get("Retry-After") != "30" || body != "" {
		t.Errorf("second answer = %d %q %v", resp.StatusCode, body, resp.Header)
	}
	resp = do(t, http.MethodGet, s.URL()+"/api/review-alpha", "", nil)
	if body := readAll(t, resp); resp.StatusCode != http.StatusOK || body != "plain" {
		t.Errorf("third answer = %d %q", resp.StatusCode, body)
	}
	if n := len(s.Requests()); n != 3 {
		t.Errorf("recorded %d requests, want 3", n)
	}
}

func TestServerSentEvents(t *testing.T) {
	s := fakea2a.New(t)
	s.Script(fakea2a.Response{
		Header: http.Header{"Content-Type": {"text/event-stream"}},
		Events: [][]byte{[]byte("data: {\"n\":1}\n\n"), []byte("data: {\"n\":2}\n\n")},
	})
	resp := do(t, http.MethodPost, s.URL()+"/api/review-alpha", "{}", nil)
	defer func() { _ = resp.Body.Close() }()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type = %q", ct)
	}
	var lines []string
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		if sc.Text() != "" {
			lines = append(lines, sc.Text())
		}
	}
	if len(lines) != 2 || lines[0] != `data: {"n":1}` || lines[1] != `data: {"n":2}` {
		t.Errorf("events = %q", lines)
	}
}
