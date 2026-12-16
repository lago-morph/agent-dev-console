package inbound

import (
	"bufio"
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lago-morph/agent-dev-console/pkg/contracttest/fakea2a"
	"github.com/lago-morph/agent-dev-console/pkg/telemetry"
)

// Credential values of the test table; CANARY values so a leak is visible.
var testSecrets = map[SecretKey][]byte{
	{Secret: "adc-cred-ep-bearer-token", Key: "value"}:   []byte("CANARY-ep-bearer-0123456789abcdef0123456789abcdef"),
	{Secret: "adc-cred-ep-bearer-2-token", Key: "value"}: []byte("CANARY-ep-bearer-2-0123456789abcdef0123456789abcd"),
	{Secret: "adc-cred-ep-hook-secret", Key: "value"}:    []byte("whsec_" + base64.StdEncoding.EncodeToString([]byte("CANARY-ep-hook-secret"))),
}

var signingKey = []byte("test-signing-key")

const bearerToken = "CANARY-ep-bearer-0123456789abcdef0123456789abcdef"

type env struct {
	up      *fakea2a.Server
	srv     map[string]*httptest.Server // by side
	secrets map[SecretKey][]byte
}

func newEnvWith(t *testing.T, upstream string) *env {
	t.Helper()
	e := &env{srv: map[string]*httptest.Server{}, secrets: map[SecretKey][]byte{}}
	for k, v := range testSecrets {
		e.secrets[k] = v
	}
	rt := testTable()
	rt.Upstream = upstream
	tab := mustParse(t, rt, bothSides)
	for _, side := range bothSides {
		h := NewHandler(HandlerConfig{
			Side:           side,
			Table:          func() *Table { return tab },
			Secret:         func(k SecretKey) ([]byte, bool) { v, ok := e.secrets[k]; return v, ok },
			Authenticators: Authenticators(),
			Filter:         StripFilter{},
			Identity: JWTForwarder{
				Key: func() ([]byte, error) { return signingKey, nil },
				Now: func() time.Time { return time.Unix(1_800_000_000, 0) },
			},
			Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		})
		s := httptest.NewServer(h)
		t.Cleanup(s.Close)
		e.srv[side] = s
	}
	return e
}

func newEnv(t *testing.T) *env {
	up := fakea2a.New(t)
	e := newEnvWith(t, up.URL())
	e.up = up
	return e
}

// call sends method target (raw path and query, sent as is) on a side.
func (e *env) call(t *testing.T, side, method, target string, body []byte, header http.Header) (*http.Response, []byte) {
	t.Helper()
	base, _ := url.Parse(e.srv[side].URL)
	path, query, hasQuery := strings.Cut(target, "?")
	u := &url.URL{Scheme: base.Scheme, Host: base.Host, Opaque: path, RawQuery: query, ForceQuery: hasQuery && query == ""}
	req := &http.Request{Method: method, URL: u, Header: http.Header{}, Host: base.Host}
	if body != nil {
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
	}
	for k, v := range header {
		req.Header[k] = v
	}
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, b
}

func bearer(tok string) http.Header { return http.Header{"Authorization": {"Bearer " + tok}} }

func ghSigned(body []byte, secret []byte) http.Header {
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	return http.Header{"X-Hub-Signature-256": {"sha256=" + hex.EncodeToString(mac.Sum(nil))}}
}

func hookSecret() []byte {
	return testSecrets[SecretKey{Secret: "adc-cred-ep-hook-secret", Key: "value"}]
}

func expectProblem(t *testing.T, name string, resp *http.Response, body []byte, status int, typ string) {
	t.Helper()
	if resp.StatusCode != status {
		t.Errorf("%s: status %d, want %d (%s)", name, resp.StatusCode, status, body)
		return
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("%s: Content-Type %q", name, ct)
	}
	var p map[string]any
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if len(p) != 4 || p["type"] != ProblemTypeBase+typ || p["status"] != float64(status) {
		t.Errorf("%s: problem %s", name, body)
	}
}

// IT-PROXY-43 (with -39): the first failing check wins, in the order
// 404 (steps 1/2) → 401 → 404 (4b); open never yields 401; no upstream call
// for any proxy non-2xx; everything passing is forwarded whatever the body
// and the method.
func TestStatusOrderMatrix(t *testing.T) {
	e := newEnv(t)
	hookBody := []byte(`{"jsonrpc":"2.0","id":1,"method":"SendMessage"}`)
	type ep struct {
		name     string
		goodAuth func([]byte) http.Header
		badAuth  func([]byte) http.Header
		agent    string // subscribed
	}
	eps := []ep{
		{"ep-open", func([]byte) http.Header { return nil }, func([]byte) http.Header { return bearer("wrong") }, "at-beta-stub-a"},
		{"ep-bearer", func([]byte) http.Header { return bearer(bearerToken) }, func([]byte) http.Header { return bearer("wrong") }, "at-beta-stub-a"},
		{"ep-hook", func(b []byte) http.Header { return ghSigned(b, hookSecret()) }, func(b []byte) http.Header { return ghSigned(b, []byte("wrong")) }, "at-hook-stub-b"},
	}
	bodies := [][]byte{hookBody, []byte("plain text"), []byte("{not json")}
	n := 0
	for _, x := range eps {
		for _, path := range []string{"short", "unknown", "disabled", "wrong-side", "ok"} {
			for _, goodAuth := range []bool{true, false} {
				for _, subscribed := range []bool{true, false} {
					for _, body := range bodies {
						for _, method := range []string{http.MethodPost, http.MethodGet} {
							side := SideInternal
							agent := x.agent
							if !subscribed {
								agent = "at-hook-stub-b"
								if x.name == "ep-hook" {
									agent = "at-alpha-stub-b"
								}
							}
							target := "/" + x.name + "/" + agent
							switch path {
							case "short":
								target = "/" + x.name
							case "unknown":
								target = "/ep-unknown/" + agent
							case "disabled":
								target = "/ep-off/" + agent
							case "wrong-side":
								side, target = SideExternal, "/ep-bearer-2/at-beta-stub-a"
							}
							if side == SideExternal {
								// wrong-side only; the external base path is /agents.
								target = "/agents" + target
							}
							h := x.badAuth(body)
							if goodAuth {
								h = x.goodAuth(body)
							}
							want := http.StatusOK
							switch {
							case path != "ok":
								want = http.StatusNotFound
							case !goodAuth && x.name != "ep-open":
								want = http.StatusUnauthorized
							case !subscribed:
								want = http.StatusNotFound
							}
							before := len(e.up.Requests())
							resp, b := e.call(t, side, method, target, body, h)
							name := fmt.Sprintf("%s %s %s auth=%v sub=%v %q", x.name, path, method, goodAuth, subscribed, body)
							if resp.StatusCode != want {
								t.Errorf("%s: %d, want %d", name, resp.StatusCode, want)
							}
							calls := len(e.up.Requests()) - before
							if (want == http.StatusOK) != (calls == 1) || calls > 1 {
								t.Errorf("%s: %d upstream calls", name, calls)
							}
							if want != http.StatusOK {
								typ := "notFound"
								if want == http.StatusUnauthorized {
									typ = "unauthenticated"
								}
								expectProblem(t, name, resp, b, want, typ)
							}
							n++
						}
					}
				}
			}
		}
	}
	if n != 3*5*2*2*3*2 {
		t.Fatalf("matrix ran %d cases", n)
	}
}

// IT-PROXY-05, -24, -37, -39 (a): every 404 has the same body.
func TestNotFoundIdentical(t *testing.T) {
	e := newEnv(t)
	tok := bearer(bearerToken)
	cases := []struct {
		side, target string
		h            http.Header
	}{
		{SideInternal, "/ep-unknown/at-beta-stub-a", nil},
		{SideInternal, "/ep-off/at-beta-stub-a", nil},
		{SideExternal, "/agents/ep-bearer-2/at-beta-stub-a", tok},
		{SideInternal, "/ep-open", nil},
		{SideInternal, "/", nil},
		{SideInternal, "/ep-open/nope", nil},
		{SideInternal, "/ep-open/at-hook-stub-b", nil}, // not subscribed
		{SideInternal, "/ep-bearer/nope", tok},
		{SideInternal, "/ep-bearer/at-beta", tok},               // Worker name only
		{SideInternal, "/ep-bearer/at-beta-stub-a-x", tok},      // prefix of another
		{SideInternal, "/ep-bearer/at-hook-stub-b", tok},        // IT-PROXY-39 (a)
		{SideExternal, "/ep-bearer/at-beta-stub-a", tok},        // internal base path on the external side
		{SideInternal, "/agents/ep-bearer/at-beta-stub-a", tok}, // external base path on the internal side
	}
	var first []byte
	for _, c := range cases {
		resp, b := e.call(t, c.side, http.MethodPost, c.target, []byte("{}"), c.h)
		expectProblem(t, c.target, resp, b, http.StatusNotFound, "notFound")
		if first == nil {
			first = b
		} else if !bytes.Equal(first, b) {
			t.Errorf("%s: body %s differs from %s", c.target, b, first)
		}
	}
	if n := len(e.up.Requests()); n != 0 {
		t.Errorf("%d upstream calls", n)
	}
	// Both sides serve ep-bearer.
	for _, side := range bothSides {
		target := "/ep-bearer/at-beta-stub-a"
		if side == SideExternal {
			target = "/agents" + target
		}
		if resp, _ := e.call(t, side, http.MethodPost, target, []byte("{}"), tok); resp.StatusCode != http.StatusOK {
			t.Errorf("ep-bearer on %s: %d", side, resp.StatusCode)
		}
	}
}

// IT-PROXY-40, -39 (b, c), IT-PROXY-02.
func TestAuthenticationFailures(t *testing.T) {
	e := newEnv(t)
	other := string(testSecrets[SecretKey{Secret: "adc-cred-ep-bearer-2-token", Key: "value"}])
	body := []byte(`{"action":"opened"}`)
	tampered := ghSigned(body, hookSecret())
	stdOther := http.Header{"Webhook-Id": {"i"}, "Webhook-Timestamp": {"1"}, "Webhook-Signature": {"v1,AAAA"}}
	cases := []struct {
		name, target string
		h            http.Header
		body         []byte
	}{
		{"token of ep-bearer-2", "/ep-bearer/at-beta-stub-a", bearer(other), nil},
		{"no header", "/ep-bearer/at-beta-stub-a", nil, nil},
		{"basic", "/ep-bearer/at-beta-stub-a", http.Header{"Authorization": {"Basic eDp5"}}, nil},
		{"token in query", "/ep-bearer/at-beta-stub-a?access_token=" + bearerToken, nil, nil},
		{"wrong token, not subscribed", "/ep-bearer/at-hook-stub-b", bearer("x"), nil},
		{"no token, not subscribed", "/ep-bearer/at-hook-stub-b", nil, nil},
		{"wrong secret", "/ep-hook/at-hook-stub-b", ghSigned(body, []byte("whsec_d3Jvbmc=")), body},
		{"missing signature", "/ep-hook/at-hook-stub-b", nil, body},
		{"tampered body", "/ep-hook/at-hook-stub-b", tampered, append([]byte("x"), body...)},
		{"bad standard signature", "/ep-hook/at-hook-stub-b", stdOther, body},
	}
	var first []byte
	for _, c := range cases {
		resp, b := e.call(t, SideInternal, http.MethodPost, c.target, c.body, c.h)
		expectProblem(t, c.name, resp, b, http.StatusUnauthorized, "unauthenticated")
		if first == nil {
			first = b
		} else if !bytes.Equal(first, b) {
			t.Errorf("%s: body differs", c.name)
		}
	}
	if n := len(e.up.Requests()); n != 0 {
		t.Errorf("%d upstream calls", n)
	}
}

// IT-PROXY-42: open Endpoints forward with and without Authorization, which
// is stripped.
func TestOpenEndpoint(t *testing.T) {
	e := newEnv(t)
	for _, h := range []http.Header{nil, bearer("random")} {
		if resp, _ := e.call(t, SideInternal, http.MethodPost, "/ep-open/at-beta-stub-a", []byte("{}"), h); resp.StatusCode != http.StatusOK {
			t.Errorf("status %d", resp.StatusCode)
		}
	}
	for _, r := range e.up.Requests() {
		if got := r.Header.Values("Authorization"); len(got) != 1 || strings.Contains(got[0], "random") {
			t.Errorf("Authorization upstream = %q", got)
		}
	}
}

// IT-PROXY-46 (T1): the raw target reaches the upstream byte for byte.
func TestVerbatimTarget(t *testing.T) {
	e := newEnv(t)
	rests := []string{
		"/tasks/42?x=1&y=2",
		"/a%2Fb/%7Euser/x;y?q=a%20b&q=c&empty=&Z=1",
		"/deep/path/",
		"/.well-known/agent-card.json?v=1",
		"?",
		"?b=2&a=1&b=1",
		"",
		"/",
		"/%41%7e/x?%7E=%41",
	}
	for _, typ := range []struct {
		ep, agent string
		h         func([]byte) http.Header
	}{
		{"ep-open", "at-beta-stub-a", func([]byte) http.Header { return nil }},
		{"ep-bearer", "at-beta-stub-a", func([]byte) http.Header { return bearer(bearerToken) }},
		{"ep-hook", "at-hook-stub-b", func(b []byte) http.Header { return ghSigned(b, hookSecret()) }},
	} {
		for _, rest := range rests {
			for _, side := range bothSides {
				target := "/" + typ.ep + "/" + typ.agent + rest
				sent := target
				if side == SideExternal {
					sent = "/agents" + target
				}
				before := len(e.up.Requests())
				body := []byte("{}")
				resp, _ := e.call(t, side, http.MethodPost, sent, body, typ.h(body))
				if resp.StatusCode != http.StatusOK {
					t.Errorf("%s %s: %d", side, sent, resp.StatusCode)
					continue
				}
				got := e.up.Requests()[before]
				if got.Target != target {
					t.Errorf("%s %s: upstream target %q, want %q", side, sent, got.Target, target)
				}
			}
		}
	}
}

// IT-PROXY-55 (b): bodies are forwarded byte-identical, whatever they are.
func TestBodyUnchanged(t *testing.T) {
	e := newEnv(t)
	big := bytes.Repeat([]byte{0, 1, 2, 0xff, '\n'}, 2<<20/5)
	bodies := [][]byte{
		[]byte(`{"jsonrpc":"2.0","id":"1","method":"SendMessage","params":{"message":{"messageId":"m","role":"ROLE_USER","parts":[{"text":"hi"}]}}}`),
		[]byte(`{"jsonrpc":"2.0","id":2,"method":"SendStreamingMessage","params":{}}`),
		[]byte(`{"jsonrpc":"2.0","id":3,"method":"GetTask","params":{"id":"t"}}`),
		[]byte(`{"jsonrpc":"2.0","id":4,"method":"CreateTaskPushNotificationConfig","params":{}}`),
		[]byte("{invalid"),
		{0x00, 0xc3, 0x28, 0xff},
		{},
		big,
	}
	for _, b := range bodies {
		for _, c := range []struct {
			target string
			h      http.Header
		}{
			{"/ep-open/at-beta-stub-a", nil},
			{"/ep-bearer/at-beta-stub-a", bearer(bearerToken)},
			{"/ep-hook/at-hook-stub-b", ghSigned(b, hookSecret())},
		} {
			before := len(e.up.Requests())
			resp, _ := e.call(t, SideInternal, http.MethodPost, c.target, b, c.h)
			if resp.StatusCode != http.StatusOK {
				t.Errorf("%s (%d bytes): %d", c.target, len(b), resp.StatusCode)
				continue
			}
			if got := e.up.Requests()[before].Body; !bytes.Equal(got, b) {
				t.Errorf("%s: body changed (%d → %d bytes)", c.target, len(b), len(got))
			}
		}
	}
}

// IT-PROXY-55 (a), static: no non-test file of the proxy decodes JSON or
// YAML except the routing-table loader and the pull-request filter of bead
// adc-eye.1 (prfilter.go: verified webhook bodies of filtered routes and
// provider API responses only), and none imports an A2A package.
func TestNoBodyDecoding(t *testing.T) {
	allowed := map[string]bool{"table.go": true, "routetable.go": true, "prfilter.go": true}
	for _, dir := range []string{".", "webhook", "../../cmd/adc-inbound-proxy"} {
		files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") || allowed[filepath.Base(f)] && dir == "." {
				continue
			}
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			file, err := parser.ParseFile(token.NewFileSet(), f, src, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, imp := range file.Imports {
				if strings.Contains(strings.ToLower(imp.Path.Value), "a2a") {
					t.Errorf("%s imports %s", f, imp.Path.Value)
				}
			}
			ast.Inspect(file, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if x, ok := sel.X.(*ast.Ident); ok && (x.Name == "json" || x.Name == "yaml") &&
					strings.Contains("Unmarshal UnmarshalStrict NewDecoder", sel.Sel.Name) {
					t.Errorf("%s uses %s.%s", f, x.Name, sel.Sel.Name)
				}
				return true
			})
		}
	}
}

// IT-PROXY-56, IT-IDF-01, IT-IDF-05, IT-PROXY-23 (T1): authentication and
// client identity headers are gone, exactly one identity JWT is added, the
// keep list and forwardHeaders are kept, Host is the upstream's.
func TestHeaderStripping(t *testing.T) {
	e := newEnv(t)
	upHost := strings.TrimPrefix(e.up.URL(), "http://")
	forged := "eyJhbGciOiJub25lIn0.eyJzdWIiOiJlbmRwb2ludDpvdGhlciJ9.x"
	body := []byte(`{"x":1}`)
	for _, c := range []struct {
		target string
		auth   http.Header
	}{
		{"/ep-open/at-beta-stub-a", nil},
		{"/ep-bearer/at-beta-stub-a", bearer(bearerToken)},
		{"/ep-hook/at-hook-stub-b", ghSigned(body, hookSecret())},
	} {
		h := http.Header{
			"Proxy-Authorization": {"Basic eDp5"},
			"Cookie":              {"session=CANARY-cookie"},
			"Webhook-Signature":   {"v1,AAAA"},
			"X-User-Id":           {"alice"},
			"X-Forwarded-User":    {"alice"},
			"X-Share-Token":       {"CANARY-share"},
			"X-Adc-Caller":        {"alice"},
			"Traceparent":         {"00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"},
			"Baggage":             {"k=v"},
			"A2a-Version":         {"1.0"},
			"Content-Type":        {"application/json"},
			"Accept":              {"text/event-stream"},
			"X-Github-Event":      {"pull_request"},
			"X-Github-Delivery":   {"d-1"},
			"X-Other":             {"o"},
			"X-Forwarded-For":     {"203.0.113.9"},
			"Cf-Connecting-Ip":    {"203.0.113.9"},
		}
		for k, v := range c.auth {
			h[k] = v
		}
		// A forged identity and a mixed-case duplicate Authorization.
		h["Authorization"] = append(h["Authorization"], "Bearer "+forged, "bEaReR "+forged)
		if c.target == "/ep-bearer/at-beta-stub-a" {
			h["Authorization"] = bearer(bearerToken)["Authorization"] // one, else 401
		}
		before := len(e.up.Requests())
		resp, _ := e.call(t, SideInternal, http.MethodPost, c.target, body, h)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d", c.target, resp.StatusCode)
		}
		got := e.up.Requests()[before]
		for _, k := range []string{"Proxy-Authorization", "Cookie", "Webhook-Signature", "X-Hub-Signature-256", "X-User-Id", "X-Forwarded-User", "X-Share-Token"} {
			if v, ok := got.Header[k]; ok {
				t.Errorf("%s: %s forwarded: %q", c.target, k, v)
			}
		}
		if a := got.Header.Values("Authorization"); len(a) != 1 || strings.Contains(a[0], forged) {
			t.Errorf("%s: Authorization upstream %q", c.target, a)
		}
		for k, v := range map[string]string{
			"Traceparent": h.Get("Traceparent"), "Baggage": "k=v", "A2a-Version": "1.0", "Content-Type": "application/json",
			"Accept": "text/event-stream", "X-Github-Event": "pull_request", "X-Github-Delivery": "d-1", "X-Other": "o",
			"X-Forwarded-For": "203.0.113.9", "Cf-Connecting-Ip": "203.0.113.9",
		} {
			if got.Header.Get(k) != v {
				t.Errorf("%s: %s = %q, want %q", c.target, k, got.Header.Get(k), v)
			}
		}
		if got.Header.Get("X-Adc-Caller") != "alice" {
			// Not an identity kagent reads; passed like any other header.
			t.Errorf("%s: X-Adc-Caller dropped", c.target)
		}
		var raw bytes.Buffer
		for k, vs := range got.Header {
			fmt.Fprintf(&raw, "%s: %s\n", k, strings.Join(vs, ","))
		}
		for _, canary := range []string{bearerToken, string(hookSecret()), "CANARY-cookie", "CANARY-share"} {
			if strings.Contains(raw.String(), canary) {
				t.Errorf("%s: canary %q reached upstream", c.target, canary)
			}
		}
	}
	// Host is the upstream's (IT-IDF-05).
	resp, _ := e.call(t, SideInternal, http.MethodPost, "/ep-open/at-beta-stub-a", body, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatal(resp.StatusCode)
	}
	if h := e.up.Requests()[len(e.up.Requests())-1].Header.Get("Host"); h != "" && h != upHost {
		t.Errorf("Host = %q", h)
	}
}

// IT-IDF-02: the identity JWT.
func TestIdentityJWT(t *testing.T) {
	e := newEnv(t)
	body := []byte("{}")
	for _, c := range []struct {
		ep, target string
		h          http.Header
	}{
		{"ep-bearer", "/ep-bearer/at-beta-stub-a", bearer(bearerToken)},
		{"ep-hook", "/ep-hook/at-hook-stub-b", ghSigned(body, hookSecret())},
		{"ep-open", "/ep-open/at-beta-stub-a", nil},
	} {
		before := len(e.up.Requests())
		if resp, _ := e.call(t, SideInternal, http.MethodPost, c.target, body, c.h); resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d", c.ep, resp.StatusCode)
		}
		a := e.up.Requests()[before].Header.Values("Authorization")
		if len(a) != 1 || !strings.HasPrefix(a[0], "Bearer ") {
			t.Fatalf("%s: Authorization %q", c.ep, a)
		}
		parts := strings.Split(strings.TrimPrefix(a[0], "Bearer "), ".")
		if len(parts) != 3 {
			t.Fatalf("%s: not a JWT", c.ep)
		}
		hdr, _ := base64.RawURLEncoding.DecodeString(parts[0])
		if string(hdr) != `{"alg":"HS256","typ":"JWT"}` {
			t.Errorf("header %s", hdr)
		}
		mac := hmac.New(sha256.New, signingKey)
		mac.Write([]byte(parts[0] + "." + parts[1]))
		if sig, _ := base64.RawURLEncoding.DecodeString(parts[2]); !hmac.Equal(sig, mac.Sum(nil)) {
			t.Errorf("%s: bad signature", c.ep)
		}
		var claims map[string]any
		raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
		if err := json.Unmarshal(raw, &claims); err != nil {
			t.Fatal(err)
		}
		if claims["sub"] != "endpoint:"+c.ep || claims["iss"] != IdentityIssuer || claims["iss"] == "https://idp.ate-system.svc" {
			t.Errorf("%s: claims %v", c.ep, claims)
		}
		if exp, ok := claims["exp"].(float64); !ok || exp != float64(1_800_000_000+int64(DefaultIdentityTTL/time.Second)) {
			t.Errorf("%s: exp %v", c.ep, claims["exp"])
		}
		if _, ok := claims["actor.ate.dev"]; ok {
			t.Error("actor.ate.dev claim")
		}
	}
}

// A missing signing key → 503 (docs/04 §4.2.14 IdentityForwarder.Forward).
func TestIdentityKeyMissing(t *testing.T) {
	err := JWTForwarder{Key: func() ([]byte, error) { return nil, os.ErrNotExist }}.Forward(httptest.NewRequest("POST", "/", nil), "e")
	if err == nil {
		t.Error("Forward without key succeeded")
	}
	if (JWTForwarder{}).Forward(httptest.NewRequest("POST", "/", nil), "e") == nil {
		t.Error("Forward with nil Key succeeded")
	}
}

// IT-PROXY-60, IT-PROXY-17 (T1): answers behind the proxy pass unchanged.
func TestPassThrough(t *testing.T) {
	e := newEnv(t)
	responses := []fakea2a.Response{
		{Status: 400, Header: http.Header{"Content-Type": {"application/json"}}, Body: []byte(`{"error":"bad"}`)},
		{Status: 202, Header: http.Header{"Content-Type": {"application/json"}}, Body: []byte(`{"taskId":"t"}`)},
		{Status: 404},
		{Status: 405, Header: http.Header{"Allow": {"POST"}}, Body: []byte(`{"error":"methodNotAllowed"}`)},
		{Status: 429, Header: http.Header{"Retry-After": {"7"}}, Body: []byte("slow down")},
		{Status: 503, Body: []byte("upstream says no")},
		{Header: http.Header{"Content-Type": {"application/json"}}, Body: []byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32001,"message":"Task not found"}}`)},
	}
	e.up.Script(responses...)
	for _, want := range responses {
		resp, b := e.call(t, SideInternal, http.MethodPost, "/ep-bearer/at-beta-stub-a", []byte(`{"jsonrpc":"2.0","id":1,"method":"GetTask"}`), bearer(bearerToken))
		status := want.Status
		if status == 0 {
			status = 200
		}
		if resp.StatusCode != status || !bytes.Equal(b, want.Body) {
			t.Errorf("got %d %q, want %d %q", resp.StatusCode, b, status, want.Body)
		}
		for k := range want.Header {
			if resp.Header.Get(k) != want.Header.Get(k) {
				t.Errorf("%d: header %s = %q", status, k, resp.Header.Get(k))
			}
		}
		if resp.Header.Get("Content-Type") == "application/problem+json" {
			t.Errorf("%d rewritten into a problem", status)
		}
	}
}

// IT-PROXY-18 (T1): SSE events reach the caller one by one, before the
// upstream sends the next; the stream ends when the upstream ends it.
func TestSSEUnbuffered(t *testing.T) {
	next := make(chan struct{})
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		for i := 0; i < 3; i++ {
			_, _ = fmt.Fprintf(w, "data: {\"n\":%d}\n\n", i)
			w.(http.Flusher).Flush()
			if i < 2 {
				select {
				case <-next:
				case <-r.Context().Done():
					return
				}
			}
		}
	}))
	t.Cleanup(up.Close)
	e := newEnvWith(t, up.URL)
	req, _ := http.NewRequest(http.MethodPost, e.srv[SideInternal].URL+"/ep-open/at-beta-stub-a", strings.NewReader(`{"method":"SendStreamingMessage"}`))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Errorf("Content-Type %q", resp.Header.Get("Content-Type"))
	}
	rd := bufio.NewReader(resp.Body)
	for i := 0; i < 3; i++ {
		done := make(chan string, 1)
		go func() {
			line, _ := rd.ReadString('\n')
			_, _ = rd.ReadString('\n')
			done <- line
		}()
		select {
		case line := <-done:
			if want := fmt.Sprintf("data: {\"n\":%d}\n", i); line != want {
				t.Fatalf("event %d = %q", i, line)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("event %d not delivered before the upstream's next write (buffered)", i)
		}
		if i < 2 {
			next <- struct{}{}
		}
	}
	if rest, _ := io.ReadAll(rd); len(rest) != 0 {
		t.Errorf("trailing %q", rest)
	}
}

// adc-vg1.8: the upstream starts streaming before the request body has
// ended; the proxy keeps forwarding the body and the stream stays up. In the
// server's default (half-duplex) mode the proxy's response header would
// close the unread request body, which blocks here until the body ends (the
// caller sends the rest only after event 0) or cuts the upstream connection.
// Run behind telemetry.Handler as in the binary, so full duplex is shown to
// reach the server through its ResponseWriter wrapper.
func TestSSERequestBodyStillOpen(t *testing.T) {
	const size = 4096 // below the server's 256 KiB discard limit
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := http.NewResponseController(w).EnableFullDuplex(); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"n\":0}\n\n")
		w.(http.Flusher).Flush()
		n, _ := io.Copy(io.Discard, r.Body)
		_, _ = fmt.Fprintf(w, "data: {\"body\":%d}\n\n", n)
	}))
	t.Cleanup(up.Close)
	rt := testTable()
	rt.Upstream = up.URL
	tab := mustParse(t, rt, bothSides)
	srv := httptest.NewServer(telemetry.Handler(NewHandler(HandlerConfig{
		Side:           SideInternal,
		Table:          func() *Table { return tab },
		Authenticators: Authenticators(),
		Filter:         StripFilter{},
		Identity:       JWTForwarder{Key: func() ([]byte, error) { return signingKey, nil }},
		Transport:      &http.Transport{},
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
	})))
	t.Cleanup(srv.Close)

	pr, pw := io.Pipe()
	t.Cleanup(func() { _ = pw.Close() })
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/ep-open/at-beta-stub-a", pr)
	req.ContentLength = size
	first := make(chan struct{})
	go func() { _, _ = pw.Write(bytes.Repeat([]byte("a"), 16)); close(first) }()
	client := &http.Client{Transport: &http.Transport{}}
	type result struct {
		resp *http.Response
		err  error
	}
	rc := make(chan result, 1)
	go func() { resp, err := client.Do(req); rc <- result{resp, err} }()
	var resp *http.Response
	select {
	case r := <-rc:
		if r.err != nil {
			t.Fatal(r.err)
		}
		resp = r.resp
	case <-time.After(5 * time.Second):
		t.Fatal("no response header while the request body is still open")
	}
	defer func() { _ = resp.Body.Close() }()
	rd := bufio.NewReader(resp.Body)
	readEvent := func(i int) string {
		done := make(chan string, 1)
		go func() {
			line, _ := rd.ReadString('\n')
			_, _ = rd.ReadString('\n')
			done <- line
		}()
		select {
		case line := <-done:
			return line
		case <-time.After(5 * time.Second):
			t.Fatalf("event %d not delivered", i)
			return ""
		}
	}
	if got := readEvent(0); got != "data: {\"n\":0}\n" {
		t.Fatalf("event 0 = %q", got)
	}
	<-first
	if _, err := pw.Write(bytes.Repeat([]byte("b"), size-16)); err != nil {
		t.Fatal(err)
	}
	_ = pw.Close()
	if got, want := readEvent(1), fmt.Sprintf("data: {\"body\":%d}\n", size); got != want {
		t.Fatalf("event 1 = %q, want %q", got, want)
	}
	if rest, _ := io.ReadAll(rd); len(rest) != 0 {
		t.Errorf("trailing %q", rest)
	}
}

// IT-PROXY-38 (T1): exactly one upstream request per call, for the
// addressed Runtime Agent only.
func TestNoFanOut(t *testing.T) {
	e := newEnv(t)
	body := []byte(`{"n":1}`)
	for i := 0; i < 100; i++ {
		e.call(t, SideInternal, http.MethodPost, "/ep-bearer/at-alpha-stub-a", body, bearer(bearerToken))
		e.call(t, SideInternal, http.MethodPost, "/ep-hook/at-hook-stub-b", body, ghSigned(body, hookSecret()))
	}
	reqs := e.up.Requests()
	if len(reqs) != 200 {
		t.Fatalf("%d upstream requests, want 200", len(reqs))
	}
	for i, r := range reqs {
		want := "/ep-bearer/at-alpha-stub-a"
		if i%2 == 1 {
			want = "/ep-hook/at-hook-stub-b"
		}
		if r.Target != want {
			t.Fatalf("request %d to %s, want %s", i, r.Target, want)
		}
	}
}

// 503 cases: upstream unreachable; no table; the Endpoint's Secret not
// cached (others unaffected).
func TestUnavailable(t *testing.T) {
	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL
	dead.Close()
	e := newEnvWith(t, deadURL)
	resp, b := e.call(t, SideInternal, http.MethodPost, "/ep-open/at-beta-stub-a", []byte("{}"), nil)
	expectProblem(t, "unreachable", resp, b, http.StatusServiceUnavailable, "unavailable")

	e = newEnv(t)
	delete(e.secrets, SecretKey{Secret: "adc-cred-ep-bearer-token", Key: "value"})
	resp, b = e.call(t, SideInternal, http.MethodPost, "/ep-bearer/at-beta-stub-a", []byte("{}"), bearer(bearerToken))
	expectProblem(t, "secret missing", resp, b, http.StatusServiceUnavailable, "unavailable")
	if resp, _ := e.call(t, SideInternal, http.MethodPost, "/ep-bearer-2/at-beta-stub-a", []byte("{}"),
		bearer(string(testSecrets[SecretKey{Secret: "adc-cred-ep-bearer-2-token", Key: "value"}]))); resp.StatusCode != http.StatusOK {
		t.Errorf("other Endpoint: %d", resp.StatusCode)
	}

	h := NewHandler(HandlerConfig{Side: SideInternal, Table: func() *Table { return nil }, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/ep-open/at-beta-stub-a", nil))
	expectProblem(t, "no table", rec.Result(), rec.Body.Bytes(), http.StatusServiceUnavailable, "unavailable")
}
