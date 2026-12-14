package inbound

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/inbound/webhook"
)

func request(headers ...string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/e/a", nil)
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Add(headers[i], headers[i+1])
	}
	return r
}

func authenticate(a EndpointAuthenticator, secret []byte, r *http.Request, body []byte) AuthResult {
	return a.Authenticate(context.Background(), EndpointEntry{Name: "e", Type: a.Type()}, secret, r, body)
}

func TestAuthenticatorsByType(t *testing.T) {
	for typ, a := range Authenticators() {
		if a.Type() != typ {
			t.Errorf("Authenticators()[%q].Type() = %q", typ, a.Type())
		}
	}
	if len(Authenticators()) != 3 {
		t.Error("want open, bearer-token and webhook")
	}
}

// IT-EAUTH-01.
func TestOpen(t *testing.T) {
	a := OpenAuthenticator{}
	for _, r := range []*http.Request{request(), request("Authorization", "Bearer x")} {
		if res := authenticate(a, nil, r, nil); !res.OK {
			t.Errorf("open: %+v", res)
		}
	}
}

// IT-EAUTH-02.
func TestBearerToken(t *testing.T) {
	a := BearerTokenAuthenticator{}
	secret := []byte("T1")
	cases := []struct {
		name   string
		r      *http.Request
		ok     bool
		reason string
	}{
		{"exact", request("Authorization", "Bearer T1"), true, ""},
		{"scheme case", request("Authorization", "bearer T1"), true, ""},
		{"double space", request("Authorization", "Bearer  T1"), false, ReasonBadToken},
		{"longer token", request("Authorization", "Bearer T1x"), false, ReasonBadToken},
		{"prefix of token", request("Authorization", "Bearer T"), false, ReasonBadToken},
		{"basic", request("Authorization", "Basic VDE6"), false, ReasonMissingCredentials},
		{"missing", request(), false, ReasonMissingCredentials},
		{"empty token", request("Authorization", "Bearer "), false, ReasonMissingCredentials},
		{"scheme only", request("Authorization", "Bearer"), false, ReasonMissingCredentials},
	}
	for _, c := range cases {
		res := authenticate(a, secret, c.r, nil)
		if res.OK != c.ok || res.Reason != c.reason {
			t.Errorf("%s: %+v", c.name, res)
		}
	}
	if res := authenticate(a, nil, request("Authorization", "Bearer T1"), nil); res.OK || res.Reason != ReasonSecretUnavailable {
		t.Errorf("no secret: %+v", res)
	}
}

// IT-EAUTH-04.
func TestBearerHeaderHygiene(t *testing.T) {
	a := BearerTokenAuthenticator{}
	secret := []byte("T1")
	if res := authenticate(a, secret, request("Authorization", "Bearer T1", "Authorization", "Bearer T1"), nil); res.OK || res.Reason != ReasonMissingCredentials {
		t.Errorf("two Authorization headers: %+v", res)
	}
	for name, tok := range map[string]string{
		"CR LF":     "T1\r\nX: y",
		"NUL":       "T1\x00",
		"8 KiB":     strings.Repeat("T", 8192),
		"non-ASCII": "T1é",
	} {
		r := request()
		r.Header["Authorization"] = []string{"Bearer " + tok}
		if res := authenticate(a, secret, r, nil); res.OK || res.Reason != ReasonBadToken {
			t.Errorf("%s: %+v", name, res)
		}
	}
}

// IT-EAUTH-03: the webhook authenticator mirrors the verifier.
func TestWebhookAuthenticator(t *testing.T) {
	a := Authenticators()[TypeWebhook]
	secret := []byte("whsec_c2VjcmV0")
	body := []byte(`{"action":"opened"}`)
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	valid := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	if res := authenticate(a, secret, request(webhook.HeaderGitHub, valid), body); !res.OK {
		t.Errorf("valid: %+v", res)
	}
	if res := authenticate(a, secret, request(webhook.HeaderGitHub, valid), append(body, ' ')); res.OK || res.Reason != ReasonBadSignature {
		t.Errorf("tampered: %+v", res)
	}
	if res := authenticate(a, secret, request(), body); res.OK || res.Reason != ReasonMissingCredentials {
		t.Errorf("missing: %+v", res)
	}
	r := request(webhook.HeaderID, "i", webhook.HeaderTimestamp, "1", webhook.HeaderSignature, "v1,AAAA")
	if res := authenticate(a, []byte("no-prefix"), r, body); res.OK || res.Reason != ReasonBadSignature {
		t.Errorf("bad secret format: %+v", res)
	}
	if res := authenticate(a, nil, request(webhook.HeaderGitHub, valid), body); res.OK || res.Reason != ReasonSecretUnavailable {
		t.Errorf("no secret: %+v", res)
	}
}
