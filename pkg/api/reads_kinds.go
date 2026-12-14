package api

import (
	"net/http"

	"github.com/lago-morph/agent-dev-console/pkg/core"
)

// The read operations E3, E5 and E9 of every kind (docs/04 §4.3.4).

// ListWorkers implements E3 for Workers.
func (s *Server) ListWorkers(w http.ResponseWriter, r *http.Request, p ListWorkersParams) {
	s.list(w, r, core.KindWorker, p.Q, p.Sort, p.UsedBy)
}

// GetWorker implements E5 for Workers.
func (s *Server) GetWorker(w http.ResponseWriter, r *http.Request, name ObjectName) {
	s.get(w, r, core.KindWorker, name)
}

// ListWorkerReferrers implements E9 for Workers.
func (s *Server) ListWorkerReferrers(w http.ResponseWriter, r *http.Request, name ObjectName) {
	s.referrers(w, r, core.KindWorker, name)
}

// ListModels implements E3 for Models.
func (s *Server) ListModels(w http.ResponseWriter, r *http.Request, p ListModelsParams) {
	s.list(w, r, core.KindModel, p.Q, p.Sort, p.UsedBy)
}

// GetModel implements E5 for Models.
func (s *Server) GetModel(w http.ResponseWriter, r *http.Request, name ObjectName) {
	s.get(w, r, core.KindModel, name)
}

// ListModelReferrers implements E9 for Models.
func (s *Server) ListModelReferrers(w http.ResponseWriter, r *http.Request, name ObjectName) {
	s.referrers(w, r, core.KindModel, name)
}

// ListConnections implements E3 for Connections.
func (s *Server) ListConnections(w http.ResponseWriter, r *http.Request, p ListConnectionsParams) {
	s.list(w, r, core.KindConnection, p.Q, p.Sort, p.UsedBy)
}

// GetConnection implements E5 for Connections.
func (s *Server) GetConnection(w http.ResponseWriter, r *http.Request, name ObjectName) {
	s.get(w, r, core.KindConnection, name)
}

// ListConnectionReferrers implements E9 for Connections.
func (s *Server) ListConnectionReferrers(w http.ResponseWriter, r *http.Request, name ObjectName) {
	s.referrers(w, r, core.KindConnection, name)
}

// ListGitRepositories implements E3 for GitRepositories.
func (s *Server) ListGitRepositories(w http.ResponseWriter, r *http.Request, p ListGitRepositoriesParams) {
	s.list(w, r, core.KindGitRepository, p.Q, p.Sort, p.UsedBy)
}

// GetGitRepository implements E5 for GitRepositories.
func (s *Server) GetGitRepository(w http.ResponseWriter, r *http.Request, name ObjectName) {
	s.get(w, r, core.KindGitRepository, name)
}

// ListGitRepositoryReferrers implements E9 for GitRepositories.
func (s *Server) ListGitRepositoryReferrers(w http.ResponseWriter, r *http.Request, name ObjectName) {
	s.referrers(w, r, core.KindGitRepository, name)
}

// ListPrompts implements E3 for Prompts.
func (s *Server) ListPrompts(w http.ResponseWriter, r *http.Request, p ListPromptsParams) {
	s.list(w, r, core.KindPrompt, p.Q, p.Sort, p.UsedBy)
}

// GetPrompt implements E5 for Prompts.
func (s *Server) GetPrompt(w http.ResponseWriter, r *http.Request, name ObjectName) {
	s.get(w, r, core.KindPrompt, name)
}

// ListPromptReferrers implements E9 for Prompts.
func (s *Server) ListPromptReferrers(w http.ResponseWriter, r *http.Request, name ObjectName) {
	s.referrers(w, r, core.KindPrompt, name)
}

// ListCredentials implements E3 for Credentials.
func (s *Server) ListCredentials(w http.ResponseWriter, r *http.Request, p ListCredentialsParams) {
	s.list(w, r, core.KindCredential, p.Q, p.Sort, p.UsedBy)
}

// GetCredential implements E5 for Credentials.
func (s *Server) GetCredential(w http.ResponseWriter, r *http.Request, name ObjectName) {
	s.get(w, r, core.KindCredential, name)
}

// ListCredentialReferrers implements E9 for Credentials.
func (s *Server) ListCredentialReferrers(w http.ResponseWriter, r *http.Request, name ObjectName) {
	s.referrers(w, r, core.KindCredential, name)
}

// ListEndpoints implements E3 for Endpoints.
func (s *Server) ListEndpoints(w http.ResponseWriter, r *http.Request, p ListEndpointsParams) {
	s.list(w, r, core.KindEndpoint, p.Q, p.Sort, p.UsedBy)
}

// GetEndpoint implements E5 for Endpoints.
func (s *Server) GetEndpoint(w http.ResponseWriter, r *http.Request, name ObjectName) {
	s.get(w, r, core.KindEndpoint, name)
}

// ListEndpointReferrers implements E9 for Endpoints.
func (s *Server) ListEndpointReferrers(w http.ResponseWriter, r *http.Request, name ObjectName) {
	s.referrers(w, r, core.KindEndpoint, name)
}
