package api

import (
	"net/http"

	"github.com/lago-morph/agent-dev-console/pkg/core"
)

// The write operations E4, E6, E7, E8 and E11 of every kind (docs/04 §4.3.4).

// CreateWorker implements E4 for Workers.
func (s *Server) CreateWorker(w http.ResponseWriter, r *http.Request, p CreateWorkerParams) {
	s.create(w, r, core.KindWorker, p.XADCBaseCommit)
}

// UpdateWorker implements E6 for Workers.
func (s *Server) UpdateWorker(w http.ResponseWriter, r *http.Request, name ObjectName, p UpdateWorkerParams) {
	s.update(w, r, core.KindWorker, name, p.XADCBaseCommit, false)
}

// PatchWorker implements E7 for Workers.
func (s *Server) PatchWorker(w http.ResponseWriter, r *http.Request, name ObjectName, p PatchWorkerParams) {
	s.update(w, r, core.KindWorker, name, p.XADCBaseCommit, true)
}

// DeleteWorker implements E8 for Workers.
func (s *Server) DeleteWorker(w http.ResponseWriter, r *http.Request, name ObjectName, p DeleteWorkerParams) {
	s.delete(w, r, core.KindWorker, name, p.XADCBaseCommit)
}

// SetWorkerFlags implements E11 for Workers.
func (s *Server) SetWorkerFlags(w http.ResponseWriter, r *http.Request, name ObjectName, p SetWorkerFlagsParams) {
	s.flags(w, r, core.KindWorker, name, p.XADCBaseCommit)
}

// CreateModel implements E4 for Models.
func (s *Server) CreateModel(w http.ResponseWriter, r *http.Request, p CreateModelParams) {
	s.create(w, r, core.KindModel, p.XADCBaseCommit)
}

// UpdateModel implements E6 for Models.
func (s *Server) UpdateModel(w http.ResponseWriter, r *http.Request, name ObjectName, p UpdateModelParams) {
	s.update(w, r, core.KindModel, name, p.XADCBaseCommit, false)
}

// PatchModel implements E7 for Models.
func (s *Server) PatchModel(w http.ResponseWriter, r *http.Request, name ObjectName, p PatchModelParams) {
	s.update(w, r, core.KindModel, name, p.XADCBaseCommit, true)
}

// DeleteModel implements E8 for Models.
func (s *Server) DeleteModel(w http.ResponseWriter, r *http.Request, name ObjectName, p DeleteModelParams) {
	s.delete(w, r, core.KindModel, name, p.XADCBaseCommit)
}

// SetModelFlags implements E11 for Models.
func (s *Server) SetModelFlags(w http.ResponseWriter, r *http.Request, name ObjectName, p SetModelFlagsParams) {
	s.flags(w, r, core.KindModel, name, p.XADCBaseCommit)
}

// CreateConnection implements E4 for Connections.
func (s *Server) CreateConnection(w http.ResponseWriter, r *http.Request, p CreateConnectionParams) {
	s.create(w, r, core.KindConnection, p.XADCBaseCommit)
}

// UpdateConnection implements E6 for Connections.
func (s *Server) UpdateConnection(w http.ResponseWriter, r *http.Request, name ObjectName, p UpdateConnectionParams) {
	s.update(w, r, core.KindConnection, name, p.XADCBaseCommit, false)
}

// PatchConnection implements E7 for Connections.
func (s *Server) PatchConnection(w http.ResponseWriter, r *http.Request, name ObjectName, p PatchConnectionParams) {
	s.update(w, r, core.KindConnection, name, p.XADCBaseCommit, true)
}

// DeleteConnection implements E8 for Connections.
func (s *Server) DeleteConnection(w http.ResponseWriter, r *http.Request, name ObjectName, p DeleteConnectionParams) {
	s.delete(w, r, core.KindConnection, name, p.XADCBaseCommit)
}

// SetConnectionFlags implements E11 for Connections.
func (s *Server) SetConnectionFlags(w http.ResponseWriter, r *http.Request, name ObjectName, p SetConnectionFlagsParams) {
	s.flags(w, r, core.KindConnection, name, p.XADCBaseCommit)
}

// CreateGitRepository implements E4 for GitRepositories.
func (s *Server) CreateGitRepository(w http.ResponseWriter, r *http.Request, p CreateGitRepositoryParams) {
	s.create(w, r, core.KindGitRepository, p.XADCBaseCommit)
}

// UpdateGitRepository implements E6 for GitRepositories.
func (s *Server) UpdateGitRepository(w http.ResponseWriter, r *http.Request, name ObjectName, p UpdateGitRepositoryParams) {
	s.update(w, r, core.KindGitRepository, name, p.XADCBaseCommit, false)
}

// PatchGitRepository implements E7 for GitRepositories.
func (s *Server) PatchGitRepository(w http.ResponseWriter, r *http.Request, name ObjectName, p PatchGitRepositoryParams) {
	s.update(w, r, core.KindGitRepository, name, p.XADCBaseCommit, true)
}

// DeleteGitRepository implements E8 for GitRepositories.
func (s *Server) DeleteGitRepository(w http.ResponseWriter, r *http.Request, name ObjectName, p DeleteGitRepositoryParams) {
	s.delete(w, r, core.KindGitRepository, name, p.XADCBaseCommit)
}

// SetGitRepositoryFlags implements E11 for GitRepositories.
func (s *Server) SetGitRepositoryFlags(w http.ResponseWriter, r *http.Request, name ObjectName, p SetGitRepositoryFlagsParams) {
	s.flags(w, r, core.KindGitRepository, name, p.XADCBaseCommit)
}

// CreatePrompt implements E4 for Prompts.
func (s *Server) CreatePrompt(w http.ResponseWriter, r *http.Request, p CreatePromptParams) {
	s.create(w, r, core.KindPrompt, p.XADCBaseCommit)
}

// UpdatePrompt implements E6 for Prompts.
func (s *Server) UpdatePrompt(w http.ResponseWriter, r *http.Request, name ObjectName, p UpdatePromptParams) {
	s.update(w, r, core.KindPrompt, name, p.XADCBaseCommit, false)
}

// PatchPrompt implements E7 for Prompts.
func (s *Server) PatchPrompt(w http.ResponseWriter, r *http.Request, name ObjectName, p PatchPromptParams) {
	s.update(w, r, core.KindPrompt, name, p.XADCBaseCommit, true)
}

// DeletePrompt implements E8 for Prompts.
func (s *Server) DeletePrompt(w http.ResponseWriter, r *http.Request, name ObjectName, p DeletePromptParams) {
	s.delete(w, r, core.KindPrompt, name, p.XADCBaseCommit)
}

// SetPromptFlags implements E11 for Prompts.
func (s *Server) SetPromptFlags(w http.ResponseWriter, r *http.Request, name ObjectName, p SetPromptFlagsParams) {
	s.flags(w, r, core.KindPrompt, name, p.XADCBaseCommit)
}

// CreateCredential implements E4 for Credentials.
func (s *Server) CreateCredential(w http.ResponseWriter, r *http.Request, p CreateCredentialParams) {
	s.create(w, r, core.KindCredential, p.XADCBaseCommit)
}

// UpdateCredential implements E6 for Credentials.
func (s *Server) UpdateCredential(w http.ResponseWriter, r *http.Request, name ObjectName, p UpdateCredentialParams) {
	s.update(w, r, core.KindCredential, name, p.XADCBaseCommit, false)
}

// PatchCredential implements E7 for Credentials.
func (s *Server) PatchCredential(w http.ResponseWriter, r *http.Request, name ObjectName, p PatchCredentialParams) {
	s.update(w, r, core.KindCredential, name, p.XADCBaseCommit, true)
}

// DeleteCredential implements E8 for Credentials.
func (s *Server) DeleteCredential(w http.ResponseWriter, r *http.Request, name ObjectName, p DeleteCredentialParams) {
	s.delete(w, r, core.KindCredential, name, p.XADCBaseCommit)
}

// SetCredentialFlags implements E11 for Credentials.
func (s *Server) SetCredentialFlags(w http.ResponseWriter, r *http.Request, name ObjectName, p SetCredentialFlagsParams) {
	s.flags(w, r, core.KindCredential, name, p.XADCBaseCommit)
}

// CreateEndpoint implements E4 for Endpoints.
func (s *Server) CreateEndpoint(w http.ResponseWriter, r *http.Request, p CreateEndpointParams) {
	s.create(w, r, core.KindEndpoint, p.XADCBaseCommit)
}

// UpdateEndpoint implements E6 for Endpoints.
func (s *Server) UpdateEndpoint(w http.ResponseWriter, r *http.Request, name ObjectName, p UpdateEndpointParams) {
	s.update(w, r, core.KindEndpoint, name, p.XADCBaseCommit, false)
}

// PatchEndpoint implements E7 for Endpoints.
func (s *Server) PatchEndpoint(w http.ResponseWriter, r *http.Request, name ObjectName, p PatchEndpointParams) {
	s.update(w, r, core.KindEndpoint, name, p.XADCBaseCommit, true)
}

// DeleteEndpoint implements E8 for Endpoints.
func (s *Server) DeleteEndpoint(w http.ResponseWriter, r *http.Request, name ObjectName, p DeleteEndpointParams) {
	s.delete(w, r, core.KindEndpoint, name, p.XADCBaseCommit)
}

// SetEndpointFlags implements E11 for Endpoints.
func (s *Server) SetEndpointFlags(w http.ResponseWriter, r *http.Request, name ObjectName, p SetEndpointFlagsParams) {
	s.flags(w, r, core.KindEndpoint, name, p.XADCBaseCommit)
}
