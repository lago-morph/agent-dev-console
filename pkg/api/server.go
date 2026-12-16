package api

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/credentials"
	"github.com/lago-morph/agent-dev-console/pkg/endpoints"
	"github.com/lago-morph/agent-dev-console/pkg/models"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
)

// Deps are the components the API server calls (docs/04 §3.2
// "Dependencies"). The composition root (cmd/adc-console) passes the real
// implementations; tests pass the F0 fakes.
type Deps struct {
	Authenticator authz.Authenticator
	Policy        authz.PolicyEngine
	Store         objectstore.ObjectStore
	Credentials   credentials.CredentialStore
	// Generator returns the complete set of generated manifests of a tree
	// (*generator.Generator; docs/04 §3.6). Its errors are the
	// cross-object validation of the tree (references, Runtime Agent ids).
	Generator Generator
	// KindDefaults are the configured per-kind defaults (Helm
	// defaults.<kind>; docs/05 §2.2.1), applied on create.
	KindDefaults authz.KindDefaults
	// Models is the model catalogue checked on every Model save (DM-INV-41)
	// and listed by E45.
	Models models.ModelCatalog
	// Endpoints computes the Endpoint URLs of E2, E37 and E44 (the resolver
	// the generator uses, docs/04 §3.18).
	Endpoints endpoints.EndpointResolver
	// Runtime is the RuntimeAdapter: its Capabilities (E2, E37) and
	// PlatformTemplate (E2, E38).
	Runtime runtime.RuntimeAdapter
	// Sessions reads the runtime's session records for the Worker session
	// viewer (FR-242, FR-243).
	Sessions runtime.SessionReader
	// Settings are the other Helm values E2 reports.
	Settings Settings
	// Codec, if set, runs the kind's own rules on every saved object (docs/04
	// §3.2 step 5: Encode, then Decode). The composition root always sets it;
	// tests that cannot import a backend leave it nil.
	Codec storage.ObjectCodec
	// Secrets is where new Credentials keep their value (Helm secrets.*).
	Secrets SecretsConfig
	// UI holds the built console UI (index.html and its assets); nil serves
	// no UI.
	UI fs.FS
	// Logger receives operational logs; nil discards them.
	Logger *slog.Logger
}

// Generator computes the generated manifests of a tree.
type Generator interface {
	Generate(ctx context.Context, s objectstore.Snapshot) ([]core.Manifest, error)
}

// SecretsConfig is Helm secrets.storeRef and secrets.remoteKeyPrefix: a new
// Credential's value is the store entry <prefix><id>; the prefix holds the
// whole key path (default "adc/credentials/", docs/05 §3.1).
type SecretsConfig struct {
	StoreRef        v1alpha1.SecretStoreRef
	RemoteKeyPrefix string
}

// Server implements the console REST API (docs/04 §3.2, §4.3).
type Server struct {
	d   Deps
	log *slog.Logger
}

var _ ServerInterface = (*Server)(nil)

// New returns a Server.
func New(d Deps) (*Server, error) {
	if d.Authenticator == nil || d.Policy == nil || d.Store == nil || d.Credentials == nil || d.Generator == nil || d.Models == nil ||
		d.Endpoints == nil || d.Runtime == nil || d.Sessions == nil {
		return nil, errors.New("api: Authenticator, Policy, Store, Credentials, Generator, Models, Endpoints, Runtime and Sessions are required")
	}
	log := d.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Server{d: d, log: log}, nil
}

// Handler returns the HTTP handler of the console: the API under /api/v1,
// the login under /auth and the UI for every other GET (docs/04 §3.2). Every
// response carries Cache-Control: no-store (docs/04 §4.3.1).
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	HandlerWithOptions(s, StdHTTPServerOptions{BaseRouter: mux, ErrorHandlerFunc: s.paramError})
	// E45's path shadows a Model named providers (reserved, R0): its write
	// verbs are 405, not Model operations (docs/07 IT-API-41).
	for _, m := range []string{http.MethodPut, http.MethodPatch, http.MethodDelete} {
		mux.HandleFunc(m+" /api/v1/models/providers", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Allow", http.MethodGet)
			s.writeError(w, r, &methodNotAllowedError{method: r.Method})
		})
	}
	mux.HandleFunc("/", s.fallback(mux))
	return noStore(s.authenticate(mux))
}

// paramError maps the generated parameter errors: a missing
// X-ADC-Base-Commit is 428 (docs/04 §4.3.1; R0 R-h), any other bad
// parameter 422 validation.
func (s *Server) paramError(w http.ResponseWriter, r *http.Request, err error) {
	var missing *RequiredHeaderError
	if errors.As(err, &missing) && missing.ParamName == "X-ADC-Base-Commit" {
		s.writeError(w, r, &errs.PreconditionRequiredError{Field: "X-ADC-Base-Commit"})
		return
	}
	param := ""
	var (
		req  *RequiredParamError
		form *InvalidParamFormatError
		many *TooManyValuesForParamError
	)
	switch {
	case errors.As(err, &missing):
		param = missing.ParamName
	case errors.As(err, &req):
		param = req.ParamName
	case errors.As(err, &form):
		param = form.ParamName
	case errors.As(err, &many):
		param = many.ParamName
	}
	s.writeError(w, r, &errs.ValidationError{Fields: []errs.FieldError{{Path: param, Code: "InvalidParameter", Message: err.Error()}}})
}

// fallback serves what no operation matched: a known API path with another
// method is 405, an unknown API or auth path 404, anything else the UI.
func (s *Server) fallback(mux *http.ServeMux) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isAPIPath(r.URL.Path) {
			s.serveUI(w, r)
			return
		}
		var allow []string
		for _, m := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
			probe := r.Clone(r.Context())
			probe.Method = m
			if _, pattern := mux.Handler(probe); pattern != "" && pattern != "/" {
				allow = append(allow, m)
			}
		}
		if len(allow) > 0 {
			w.Header().Set("Allow", strings.Join(allow, ", "))
			s.writeError(w, r, &methodNotAllowedError{method: r.Method})
			return
		}
		writeProblem(w, r, Problem{Status: http.StatusNotFound, Code: codeNotFound, Detail: ptr("No such operation.")})
	}
}

func isAPIPath(p string) bool {
	return p == "/api" || strings.HasPrefix(p, "/api/") || p == "/auth" || strings.HasPrefix(p, "/auth/")
}

// serveUI serves the UI's files; a path that is no file gets index.html, so
// that the UI's own routes load (single-page application).
func (s *Server) serveUI(w http.ResponseWriter, r *http.Request) {
	if s.d.UI == nil || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		writeProblem(w, r, Problem{Status: http.StatusNotFound, Code: codeNotFound, Detail: ptr("Not found.")})
		return
	}
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}
	if st, err := fs.Stat(s.d.UI, name); err != nil || st.IsDir() {
		name = "index.html"
	}
	http.ServeFileFS(w, r, s.d.UI, name)
}

// noStore sets Cache-Control: no-store on every response (docs/04 §4.3.1).
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

type (
	principalKey struct{}
	actingKey    struct{}
)

// authenticate resolves the Principal of every /api/ request before any
// other check (docs/04 §3.2 step 1; 401 first, docs/07 IT-PM-08). /auth/*
// and the UI's files need no login. An admin who sends X-ADC-Act-As: user
// acts as a user (docs/00 §28, FR-241): the Principal in the context has
// role user, so every decision of the request is a user's.
func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api" && !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		p, err := s.d.Authenticator.Authenticate(r.Context(), r)
		if err != nil {
			s.writeError(w, r, err)
			return
		}
		p, acting := authz.ActAs(p, r.Header.Get(authz.ActAsHeader))
		ctx := context.WithValue(context.WithValue(r.Context(), principalKey{}, p), actingKey{}, acting)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// principal returns the Principal that authenticate put in the context:
// the role that decides, user for an admin acting as user.
func principal(ctx context.Context) core.Principal {
	p, _ := ctx.Value(principalKey{}).(core.Principal)
	return p
}

// actingAsUser reports whether the request's admin acts as user.
func actingAsUser(ctx context.Context) bool {
	a, _ := ctx.Value(actingKey{}).(bool)
	return a
}
