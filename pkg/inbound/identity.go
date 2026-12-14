package inbound

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

// IdentityIssuer is the iss claim of the identity JWT. It is part of the
// principal kagent derives (b64url("trusted-proxy:"+iss).b64url(sub); docs/06
// §6.4, SP-05), so changing it orphans every existing session and task: it is
// a constant, not a setting (A-49 default, docs/owner-review/2026-12-14-orch/
// adc-w0t.md C-7). It must not be https://idp.ate-system.svc.
const IdentityIssuer = "adc-inbound-proxy"

// DefaultIdentityTTL is the default lifetime of an identity JWT
// (inbound.proxy.identityJwt.ttl, docs/04 §9.1).
const DefaultIdentityTTL = 5 * time.Minute

// JWTForwarder is the IdentityForwarder of docs/04 §3.17 and §4.2.14: it sets
// exactly one "Authorization: Bearer <JWT>" with the claims iss
// (IdentityIssuer), sub (SubjectPrefix + endpoint), iat and exp, signed
// HS256 with the key from Key (A-49 default: keep signing; kagent does not
// verify the signature).
type JWTForwarder struct {
	// SubjectPrefix is the routing table's identity.subjectPrefix.
	SubjectPrefix string
	// TTL is the lifetime of a JWT; 0 means DefaultIdentityTTL.
	TTL time.Duration
	// Key returns the signing key (inbound.proxy.identityJwt.signingKey). An
	// error or an empty key fails Forward.
	Key func() ([]byte, error)
	// Now returns the current time; nil means time.Now.
	Now func() time.Time
}

var _ IdentityForwarder = JWTForwarder{}

// errNoSigningKey is returned by Forward when the signing key is missing.
var errNoSigningKey = errors.New("identity: signing key unavailable")

// Forward implements IdentityForwarder.
func (f JWTForwarder) Forward(out *http.Request, endpoint string) error {
	if f.Key == nil {
		return errNoSigningKey
	}
	key, err := f.Key()
	if err != nil || len(key) == 0 {
		return errNoSigningKey
	}
	now := time.Now
	if f.Now != nil {
		now = f.Now
	}
	ttl := f.TTL
	if ttl == 0 {
		ttl = DefaultIdentityTTL
	}
	t := now()
	claims, err := json.Marshal(struct {
		Iss string `json:"iss"`
		Sub string `json:"sub"`
		Iat int64  `json:"iat"`
		Exp int64  `json:"exp"`
	}{IdentityIssuer, f.SubjectPrefix + endpoint, t.Unix(), t.Add(ttl).Unix()})
	if err != nil {
		return err
	}
	enc := base64.RawURLEncoding
	signed := enc.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`)) + "." + enc.EncodeToString(claims)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(signed))
	out.Header.Del("Authorization")
	out.Header.Set("Authorization", "Bearer "+signed+"."+enc.EncodeToString(mac.Sum(nil)))
	return nil
}
