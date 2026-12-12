package mockoidc_test

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/contracttest/mockoidc"
)

func getJSON(t *testing.T, resp *http.Response, err error) map[string]any {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("status %d, body is not JSON: %v", resp.StatusCode, err)
	}
	return out
}

// code signs in at the authorization endpoint and returns the code.
func code(t *testing.T, p *mockoidc.Provider, query string) string {
	t.Helper()
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Get(p.AuthorizationEndpoint() + "?" + query)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	back, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || resp.StatusCode != http.StatusFound {
		t.Fatalf("authorize answered %d, Location %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if !strings.HasPrefix(back.String(), "http://console.test/cb?") || back.Query().Get("state") != "s1" {
		t.Fatalf("redirected to %s, want the redirect_uri with state s1", back)
	}
	return back.Query().Get("code")
}

func claimsOf(t *testing.T, token map[string]any) map[string]any {
	t.Helper()
	parts := strings.Split(token["id_token"].(string), ".")
	if len(parts) != 3 {
		t.Fatalf("id_token has %d parts", len(parts))
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil {
		t.Fatal(err)
	}
	return claims
}

func TestProvider(t *testing.T) {
	p := mockoidc.New(t)
	const query = "response_type=code&client_id=adc-console&state=s1&nonce=n1&redirect_uri=http%3A%2F%2Fconsole.test%2Fcb"

	resp, err := p.Client().Get(p.Issuer() + "/.well-known/openid-configuration")
	d := getJSON(t, resp, err)
	if d["issuer"] != p.Issuer() || d["authorization_endpoint"] != p.AuthorizationEndpoint() {
		t.Errorf("discovery = %v", d)
	}
	resp, err = p.Client().Get(d["jwks_uri"].(string))
	if keys, _ := getJSON(t, resp, err)["keys"].([]any); len(keys) != 1 {
		t.Errorf("JWKS has %d keys, want 1", len(keys))
	}

	exchange := func(c string) (int, map[string]any) {
		resp, err := p.Client().PostForm(d["token_endpoint"].(string), url.Values{"grant_type": {"authorization_code"}, "code": {c}})
		out := getJSON(t, resp, err)
		return resp.StatusCode, out
	}

	// Default claims.
	c := code(t, p, query)
	status, tok := exchange(c)
	if status != http.StatusOK {
		t.Fatalf("token endpoint answered %d: %v", status, tok)
	}
	claims := claimsOf(t, tok)
	if claims["iss"] != p.Issuer() || claims["sub"] != mockoidc.DefaultSubject || claims["aud"] != "adc-console" || claims["nonce"] != "n1" {
		t.Errorf("default claims = %v", claims)
	}
	// A code is used once.
	if status, _ := exchange(c); status != http.StatusBadRequest {
		t.Errorf("second use of a code answered %d, want 400", status)
	}

	// Configured claims are added and replace defaults.
	p.SetClaims(map[string]any{"sub": "sub-alice", "groups": []string{"adc-admins"}, "aud": "other"})
	_, tok = exchange(code(t, p, query))
	claims = claimsOf(t, tok)
	if claims["sub"] != "sub-alice" || claims["aud"] != "other" || len(claims["groups"].([]any)) != 1 {
		t.Errorf("configured claims = %v", claims)
	}

	// An authorization request without a redirect_uri is refused.
	resp, err = p.Client().Get(p.AuthorizationEndpoint() + "?response_type=code&client_id=x")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("authorize without redirect_uri answered %d, want 400", resp.StatusCode)
	}
}
