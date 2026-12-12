package api

import (
	"net/http"
	"testing"
)

// The paths of api/openapi.yaml must register on a net/http ServeMux
// together: ServeMux panics on two patterns that conflict.
func TestGeneratedRoutesRegister(t *testing.T) {
	HandlerFromMux(struct{ ServerInterface }{}, http.NewServeMux())
}
