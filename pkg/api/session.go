package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/lago-morph/agent-dev-console/pkg/core"
)

// GetMe implements E1: the logged-in principal and its real role; an admin
// acting as user is reported as admin with actingAsUser (docs/00 §28,
// FR-241).
func (s *Server) GetMe(w http.ResponseWriter, r *http.Request) {
	p, acting := principal(r.Context()), actingAsUser(r.Context())
	role := p.Role
	if acting {
		role = core.RoleAdmin
	}
	me := Me{Subject: p.Subject, Issuer: p.Issuer, Role: MeRole(role), ActingAsUser: acting}
	if p.DisplayName != "" {
		me.DisplayName = ptr(p.DisplayName)
	}
	writeJSON(w, http.StatusOK, me)
}

// AuthLogin implements E36 GET /auth/login: redirect to the IdP. The query
// parameter returnTo (a path of the console) is where the callback sends
// the browser after the login (authz.Authenticator.BeginLogin).
func (s *Server) AuthLogin(w http.ResponseWriter, r *http.Request, p AuthLoginParams) {
	returnTo := ""
	if p.ReturnTo != nil {
		returnTo = *p.ReturnTo
	}
	u, err := s.d.Authenticator.BeginLogin(r.Context(), w, localPath(returnTo))
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	http.Redirect(w, r, u, http.StatusFound)
}

// AuthCallback implements E36 GET /auth/callback: finish the login and
// return to the page the login started from.
func (s *Server) AuthCallback(w http.ResponseWriter, r *http.Request) {
	_, returnTo, err := s.d.Authenticator.CompleteLogin(r.Context(), w, r)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	http.Redirect(w, r, localPath(returnTo), http.StatusFound)
}

// AuthLogout implements E36 POST /auth/logout.
func (s *Server) AuthLogout(w http.ResponseWriter, r *http.Request) {
	if err := s.d.Authenticator.Logout(r.Context(), w, r); err != nil {
		s.writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// localPath keeps a redirect target inside the console: an absolute path
// without scheme or host, else "/".
func localPath(p string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasPrefix(p, "/\\") {
		return "/"
	}
	return p
}

// writeJSON writes v as an application/json response.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// HealthHandler serves /healthz and /readyz (E34) on the health port
// (docs/04 §3.2: 8081). /healthz is 200 while the process serves; /readyz
// is 200 once ready returns nil (docs/04 §4.3.5 E34), else 503.
func HealthHandler(ready func() error) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		if ready != nil && ready() != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	return noStore(mux)
}
