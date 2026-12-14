// Code below is the not-yet-implemented part of ServerInterface. Each later
// bead of epic C5 (adc-b1y) implements its operations as methods of Server,
// which take precedence over these; the file goes away with the last one.

package api

import "net/http"

// unimplemented answers every operation with 501 Problem code internal.
type unimplemented struct{}

func (unimplemented) GetConfig(w http.ResponseWriter, r *http.Request) { notImplemented(w, r) }
func (unimplemented) ListConnections(w http.ResponseWriter, r *http.Request, _ ListConnectionsParams) {
	notImplemented(w, r)
}
func (unimplemented) CreateConnection(w http.ResponseWriter, r *http.Request, _ CreateConnectionParams) {
	notImplemented(w, r)
}
func (unimplemented) DeleteConnection(w http.ResponseWriter, r *http.Request, _ ObjectName, _ DeleteConnectionParams) {
	notImplemented(w, r)
}
func (unimplemented) GetConnection(w http.ResponseWriter, r *http.Request, _ ObjectName) {
	notImplemented(w, r)
}
func (unimplemented) PatchConnection(w http.ResponseWriter, r *http.Request, _ ObjectName, _ PatchConnectionParams) {
	notImplemented(w, r)
}
func (unimplemented) UpdateConnection(w http.ResponseWriter, r *http.Request, _ ObjectName, _ UpdateConnectionParams) {
	notImplemented(w, r)
}
func (unimplemented) SetConnectionFlags(w http.ResponseWriter, r *http.Request, _ ObjectName, _ SetConnectionFlagsParams) {
	notImplemented(w, r)
}
func (unimplemented) ListConnectionReferrers(w http.ResponseWriter, r *http.Request, _ ObjectName) {
	notImplemented(w, r)
}
func (unimplemented) ListCredentials(w http.ResponseWriter, r *http.Request, _ ListCredentialsParams) {
	notImplemented(w, r)
}
func (unimplemented) CreateCredential(w http.ResponseWriter, r *http.Request, _ CreateCredentialParams) {
	notImplemented(w, r)
}
func (unimplemented) DeleteCredential(w http.ResponseWriter, r *http.Request, _ ObjectName, _ DeleteCredentialParams) {
	notImplemented(w, r)
}
func (unimplemented) GetCredential(w http.ResponseWriter, r *http.Request, _ ObjectName) {
	notImplemented(w, r)
}
func (unimplemented) PatchCredential(w http.ResponseWriter, r *http.Request, _ ObjectName, _ PatchCredentialParams) {
	notImplemented(w, r)
}
func (unimplemented) UpdateCredential(w http.ResponseWriter, r *http.Request, _ ObjectName, _ UpdateCredentialParams) {
	notImplemented(w, r)
}
func (unimplemented) SetCredentialFlags(w http.ResponseWriter, r *http.Request, _ ObjectName, _ SetCredentialFlagsParams) {
	notImplemented(w, r)
}
func (unimplemented) ListCredentialReferrers(w http.ResponseWriter, r *http.Request, _ ObjectName) {
	notImplemented(w, r)
}
func (unimplemented) GetCredentialValueMeta(w http.ResponseWriter, r *http.Request, _ ObjectName) {
	notImplemented(w, r)
}
func (unimplemented) SetCredentialValue(w http.ResponseWriter, r *http.Request, _ ObjectName, _ SetCredentialValueParams) {
	notImplemented(w, r)
}
func (unimplemented) DisplayCredentialValue(w http.ResponseWriter, r *http.Request, _ ObjectName) {
	notImplemented(w, r)
}
func (unimplemented) ListEndpoints(w http.ResponseWriter, r *http.Request, _ ListEndpointsParams) {
	notImplemented(w, r)
}
func (unimplemented) CreateEndpoint(w http.ResponseWriter, r *http.Request, _ CreateEndpointParams) {
	notImplemented(w, r)
}
func (unimplemented) DeleteEndpoint(w http.ResponseWriter, r *http.Request, _ ObjectName, _ DeleteEndpointParams) {
	notImplemented(w, r)
}
func (unimplemented) GetEndpoint(w http.ResponseWriter, r *http.Request, _ ObjectName) {
	notImplemented(w, r)
}
func (unimplemented) PatchEndpoint(w http.ResponseWriter, r *http.Request, _ ObjectName, _ PatchEndpointParams) {
	notImplemented(w, r)
}
func (unimplemented) UpdateEndpoint(w http.ResponseWriter, r *http.Request, _ ObjectName, _ UpdateEndpointParams) {
	notImplemented(w, r)
}
func (unimplemented) SetEndpointFlags(w http.ResponseWriter, r *http.Request, _ ObjectName, _ SetEndpointFlagsParams) {
	notImplemented(w, r)
}
func (unimplemented) ListEndpointReferrers(w http.ResponseWriter, r *http.Request, _ ObjectName) {
	notImplemented(w, r)
}
func (unimplemented) GetEndpointUrls(w http.ResponseWriter, r *http.Request, _ ObjectName) {
	notImplemented(w, r)
}
func (unimplemented) ListGitRepositories(w http.ResponseWriter, r *http.Request, _ ListGitRepositoriesParams) {
	notImplemented(w, r)
}
func (unimplemented) CreateGitRepository(w http.ResponseWriter, r *http.Request, _ CreateGitRepositoryParams) {
	notImplemented(w, r)
}
func (unimplemented) DeleteGitRepository(w http.ResponseWriter, r *http.Request, _ ObjectName, _ DeleteGitRepositoryParams) {
	notImplemented(w, r)
}
func (unimplemented) GetGitRepository(w http.ResponseWriter, r *http.Request, _ ObjectName) {
	notImplemented(w, r)
}
func (unimplemented) PatchGitRepository(w http.ResponseWriter, r *http.Request, _ ObjectName, _ PatchGitRepositoryParams) {
	notImplemented(w, r)
}
func (unimplemented) UpdateGitRepository(w http.ResponseWriter, r *http.Request, _ ObjectName, _ UpdateGitRepositoryParams) {
	notImplemented(w, r)
}
func (unimplemented) SetGitRepositoryFlags(w http.ResponseWriter, r *http.Request, _ ObjectName, _ SetGitRepositoryFlagsParams) {
	notImplemented(w, r)
}
func (unimplemented) ListGitRepositoryReferrers(w http.ResponseWriter, r *http.Request, _ ObjectName) {
	notImplemented(w, r)
}
func (unimplemented) GetMe(w http.ResponseWriter, r *http.Request) { notImplemented(w, r) }
func (unimplemented) ListModels(w http.ResponseWriter, r *http.Request, _ ListModelsParams) {
	notImplemented(w, r)
}
func (unimplemented) CreateModel(w http.ResponseWriter, r *http.Request, _ CreateModelParams) {
	notImplemented(w, r)
}
func (unimplemented) ListModelProviders(w http.ResponseWriter, r *http.Request) { notImplemented(w, r) }
func (unimplemented) DeleteModel(w http.ResponseWriter, r *http.Request, _ ObjectName, _ DeleteModelParams) {
	notImplemented(w, r)
}
func (unimplemented) GetModel(w http.ResponseWriter, r *http.Request, _ ObjectName) {
	notImplemented(w, r)
}
func (unimplemented) PatchModel(w http.ResponseWriter, r *http.Request, _ ObjectName, _ PatchModelParams) {
	notImplemented(w, r)
}
func (unimplemented) UpdateModel(w http.ResponseWriter, r *http.Request, _ ObjectName, _ UpdateModelParams) {
	notImplemented(w, r)
}
func (unimplemented) SetModelFlags(w http.ResponseWriter, r *http.Request, _ ObjectName, _ SetModelFlagsParams) {
	notImplemented(w, r)
}
func (unimplemented) ListModelReferrers(w http.ResponseWriter, r *http.Request, _ ObjectName) {
	notImplemented(w, r)
}
func (unimplemented) ListPrompts(w http.ResponseWriter, r *http.Request, _ ListPromptsParams) {
	notImplemented(w, r)
}
func (unimplemented) CreatePrompt(w http.ResponseWriter, r *http.Request, _ CreatePromptParams) {
	notImplemented(w, r)
}
func (unimplemented) DeletePrompt(w http.ResponseWriter, r *http.Request, _ ObjectName, _ DeletePromptParams) {
	notImplemented(w, r)
}
func (unimplemented) GetPrompt(w http.ResponseWriter, r *http.Request, _ ObjectName) {
	notImplemented(w, r)
}
func (unimplemented) PatchPrompt(w http.ResponseWriter, r *http.Request, _ ObjectName, _ PatchPromptParams) {
	notImplemented(w, r)
}
func (unimplemented) UpdatePrompt(w http.ResponseWriter, r *http.Request, _ ObjectName, _ UpdatePromptParams) {
	notImplemented(w, r)
}
func (unimplemented) SetPromptFlags(w http.ResponseWriter, r *http.Request, _ ObjectName, _ SetPromptFlagsParams) {
	notImplemented(w, r)
}
func (unimplemented) ListPromptReferrers(w http.ResponseWriter, r *http.Request, _ ObjectName) {
	notImplemented(w, r)
}
func (unimplemented) GetPlatform(w http.ResponseWriter, r *http.Request) { notImplemented(w, r) }
func (unimplemented) ListWorkers(w http.ResponseWriter, r *http.Request, _ ListWorkersParams) {
	notImplemented(w, r)
}
func (unimplemented) CreateWorker(w http.ResponseWriter, r *http.Request, _ CreateWorkerParams) {
	notImplemented(w, r)
}
func (unimplemented) DeleteWorker(w http.ResponseWriter, r *http.Request, _ ObjectName, _ DeleteWorkerParams) {
	notImplemented(w, r)
}
func (unimplemented) GetWorker(w http.ResponseWriter, r *http.Request, _ ObjectName) {
	notImplemented(w, r)
}
func (unimplemented) PatchWorker(w http.ResponseWriter, r *http.Request, _ ObjectName, _ PatchWorkerParams) {
	notImplemented(w, r)
}
func (unimplemented) UpdateWorker(w http.ResponseWriter, r *http.Request, _ ObjectName, _ UpdateWorkerParams) {
	notImplemented(w, r)
}
func (unimplemented) GetWorkerEndpoints(w http.ResponseWriter, r *http.Request, _ ObjectName) {
	notImplemented(w, r)
}
func (unimplemented) SetWorkerFlags(w http.ResponseWriter, r *http.Request, _ ObjectName, _ SetWorkerFlagsParams) {
	notImplemented(w, r)
}
func (unimplemented) ListWorkerReferrers(w http.ResponseWriter, r *http.Request, _ ObjectName) {
	notImplemented(w, r)
}
func (unimplemented) AuthCallback(w http.ResponseWriter, r *http.Request) { notImplemented(w, r) }
func (unimplemented) AuthLogin(w http.ResponseWriter, r *http.Request)    { notImplemented(w, r) }
func (unimplemented) AuthLogout(w http.ResponseWriter, r *http.Request)   { notImplemented(w, r) }
