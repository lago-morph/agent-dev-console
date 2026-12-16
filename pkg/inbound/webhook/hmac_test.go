package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"testing"
)

// Example of the Standard Webhooks specification (and its reference
// libraries' tests).
const (
	stdSecret = "whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw"
	stdID     = "msg_p5jXN8AQM9LWM0D4loKWxJek"
	stdTS     = "1614265330"
	stdBody   = `{"test": 2432232314}`
	stdSig    = "v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE="
)

// Example of GitHub's "Validating webhook deliveries" documentation.
const (
	ghSecret = "It's a Secret to Everybody"
	ghBody   = "Hello, World!"
	ghSig    = "sha256=757107ea0eb2509fc211221cce984b8a37570b6d7586c22c46f4379c8b043e17"
)

func stdHeaders(id, ts, sig string) http.Header {
	h := http.Header{}
	if id != "" {
		h.Set(HeaderID, id)
	}
	if ts != "" {
		h.Set(HeaderTimestamp, ts)
	}
	if sig != "" {
		h.Set(HeaderSignature, sig)
	}
	return h
}

func sign(secret, id, ts, body string) string {
	key, _ := standardKey([]byte(secret))
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + ts + "." + body))
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func ghSign(secret, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func verify(secret string, h http.Header, body string) Result {
	return HMACVerifier{}.Verify(context.Background(), []byte(secret), h, []byte(body))
}

// IT-WV-01.
func TestVerifyStandard(t *testing.T) {
	cases := map[string]http.Header{
		"spec vector":      stdHeaders(stdID, stdTS, stdSig),
		"two entries":      stdHeaders(stdID, stdTS, "v1,Zm9vYmFy "+stdSig),
		"other version":    stdHeaders(stdID, stdTS, "v1a,abc "+stdSig),
		"old timestamp":    stdHeaders(stdID, "1", sign(stdSecret, stdID, "1", stdBody)),
		"future timestamp": stdHeaders(stdID, "99999999999", sign(stdSecret, stdID, "99999999999", stdBody)),
	}
	for name, h := range cases {
		if r := verify(stdSecret, h, stdBody); !r.OK {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if r := verify(stdSecret, stdHeaders(stdID, stdTS, sign(stdSecret, stdID, stdTS, "")), ""); !r.OK {
		t.Errorf("empty body: %+v", r)
	}
}

// IT-WV-02.
func TestVerifyFailures(t *testing.T) {
	cases := []struct {
		name   string
		secret string
		h      http.Header
		body   string
		reason string
	}{
		{"missing signature", stdSecret, stdHeaders(stdID, stdTS, ""), stdBody, ReasonMissingSignature},
		{"missing id", stdSecret, stdHeaders("", stdTS, stdSig), stdBody, ReasonMissingSignature},
		{"missing timestamp", stdSecret, stdHeaders(stdID, "", stdSig), stdBody, ReasonMissingSignature},
		{"no headers", stdSecret, http.Header{}, stdBody, ReasonMissingSignature},
		{"no v1 prefix", stdSecret, stdHeaders(stdID, stdTS, stdSig[3:]), stdBody, ReasonBadSignature},
		{"not base64", stdSecret, stdHeaders(stdID, stdTS, "v1,***"), stdBody, ReasonBadSignature},
		{"body mutated", stdSecret, stdHeaders(stdID, stdTS, stdSig), `{"test": 2432232315}`, ReasonBadSignature},
		{"id changed", stdSecret, stdHeaders(stdID+"x", stdTS, stdSig), stdBody, ReasonBadSignature},
		{"timestamp changed", stdSecret, stdHeaders(stdID, "1614265331", stdSig), stdBody, ReasonBadSignature},
		{"wrong secret", "whsec_" + base64.StdEncoding.EncodeToString([]byte("other")), stdHeaders(stdID, stdTS, stdSig), stdBody, ReasonBadSignature},
		{"secret without prefix", "MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw", stdHeaders(stdID, stdTS, stdSig), stdBody, ReasonBadSecretFormat},
		{"secret not base64", "whsec_***", stdHeaders(stdID, stdTS, stdSig), stdBody, ReasonBadSecretFormat},
		{"empty secret", "", stdHeaders(stdID, stdTS, stdSig), stdBody, ReasonBadSecretFormat},
	}
	for _, c := range cases {
		r := verify(c.secret, c.h, c.body)
		if r.OK || r.Reason != c.reason {
			t.Errorf("%s: %+v, want reason %s", c.name, r, c.reason)
		}
	}
}

// IT-WV-09 (T0).
func TestVerifyGitHub(t *testing.T) {
	h := http.Header{}
	h.Set(HeaderGitHub, ghSig)
	if r := verify(ghSecret, h, ghBody); !r.OK {
		t.Errorf("GitHub documentation vector: %+v", r)
	}
	// Keyed with the whole stored whsec_ string, no decoding.
	h.Set(HeaderGitHub, ghSign(stdSecret, stdBody))
	if r := verify(stdSecret, h, stdBody); !r.OK {
		t.Errorf("whsec_ secret: %+v", r)
	}
	// An additional invalid Standard Webhooks signature does not matter.
	h2 := stdHeaders(stdID, stdTS, "v1,Zm9vYmFy")
	h2.Set(HeaderGitHub, ghSign(stdSecret, stdBody))
	if r := verify(stdSecret, h2, stdBody); !r.OK {
		t.Errorf("with invalid webhook-signature: %+v", r)
	}
	// Nor does an invalid GitHub signature beside a valid Standard one.
	h3 := stdHeaders(stdID, stdTS, stdSig)
	h3.Set(HeaderGitHub, "sha256=00")
	if r := verify(stdSecret, h3, stdBody); !r.OK {
		t.Errorf("valid standard with invalid GitHub: %+v", r)
	}
}

// IT-WV-10 (T0).
func TestVerifyGitHubRejected(t *testing.T) {
	key, _ := standardKey([]byte(stdSecret))
	decodedMAC := hmac.New(sha256.New, key)
	decodedMAC.Write([]byte(stdBody))
	valid := ghSign(stdSecret, stdBody)
	cases := []struct {
		name, value, body, reason string
	}{
		{"other secret", ghSign("whsec_other", stdBody), stdBody, ReasonBadSignature},
		{"decoded key", "sha256=" + hex.EncodeToString(decodedMAC.Sum(nil)), stdBody, ReasonBadSignature},
		{"body mutated", valid, stdBody + " ", ReasonBadSignature},
		{"no prefix", valid[len("sha256="):], stdBody, ReasonBadSignature},
		{"not hex", "sha256=zz", stdBody, ReasonBadSignature},
		{"absent", "", stdBody, ReasonMissingSignature},
	}
	for _, c := range cases {
		h := http.Header{}
		if c.value != "" {
			h.Set(HeaderGitHub, c.value)
		}
		r := verify(stdSecret, h, c.body)
		if r.OK || r.Reason != c.reason {
			t.Errorf("%s: %+v, want reason %s", c.name, r, c.reason)
		}
	}
}

// adc-eye.1: Bitbucket Cloud X-Hub-Signature "sha256=<hex>" (computed here
// as Bitbucket documents it; not tested against a live Bitbucket endpoint).
func TestVerifyBitbucket(t *testing.T) {
	h := http.Header{}
	h.Set(HeaderBitbucket, ghSign(stdSecret, stdBody))
	if r := verify(stdSecret, h, stdBody); !r.OK {
		t.Errorf("valid Bitbucket signature: %+v", r)
	}
	// Same algorithm as GitHub: the documentation vector verifies here too.
	h.Set(HeaderBitbucket, ghSig)
	if r := verify(ghSecret, h, ghBody); !r.OK {
		t.Errorf("vector: %+v", r)
	}

	cases := []struct {
		name, value, body, reason string
	}{
		{"other secret", ghSign("whsec_other", stdBody), stdBody, ReasonBadSignature},
		{"body mutated", ghSign(stdSecret, stdBody), stdBody + " ", ReasonBadSignature},
		{"not hex", "sha256=zz", stdBody, ReasonBadSignature},
		// GitHub's legacy SHA-1 header alone is not a signature we check.
		{"sha1 only", "sha1=0123", stdBody, ReasonMissingSignature},
	}
	for _, c := range cases {
		h := http.Header{}
		h.Set(HeaderBitbucket, c.value)
		r := verify(stdSecret, h, c.body)
		if r.OK || r.Reason != c.reason {
			t.Errorf("%s: %+v, want reason %s", c.name, r, c.reason)
		}
	}

	// GitHub sends both headers: a valid -256 with a legacy sha1 value passes.
	h2 := http.Header{}
	h2.Set(HeaderGitHub, ghSign(stdSecret, stdBody))
	h2.Set(HeaderBitbucket, "sha1=0123")
	if r := verify(stdSecret, h2, stdBody); !r.OK {
		t.Errorf("GitHub with legacy sha1 header: %+v", r)
	}
}
