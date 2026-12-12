// Package api holds the console REST API (C2): the handlers and the server
// stubs generated from api/openapi.yaml (docs/04 §4.3).
package api

//go:generate go tool oapi-codegen -config ../../api/oapi-codegen.yaml ../../api/openapi.yaml
