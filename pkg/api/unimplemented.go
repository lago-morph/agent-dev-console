// The not-yet-implemented part of ServerInterface. Each later bead of epic
// C5 (adc-b1y) implements its operations as methods of Server, which take
// precedence over these; the file goes away with the last one.

package api

import "net/http"

// unimplemented answers every operation with 501 Problem code internal.
type unimplemented struct{}

func (unimplemented) GetConfig(w http.ResponseWriter, r *http.Request) {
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

func (unimplemented) GetEndpointUrls(w http.ResponseWriter, r *http.Request, _ ObjectName) {
	notImplemented(w, r)
}

func (unimplemented) ListModelProviders(w http.ResponseWriter, r *http.Request) {
	notImplemented(w, r)
}

func (unimplemented) GetPlatform(w http.ResponseWriter, r *http.Request) {
	notImplemented(w, r)
}

func (unimplemented) GetWorkerEndpoints(w http.ResponseWriter, r *http.Request, _ ObjectName) {
	notImplemented(w, r)
}
