// Package egress generates the egress objects of the kagent Runtime Adapter
// (epic C14; docs/04 §3.7 ConnectionSync, GatewayToken; docs/06 §2, §3.4,
// §3.5, §4): agentgateway backends, routes and policies of every used
// Connection and GitRepository, ExternalSecret adc-gwkeys-<c>, and per
// Runtime Agent with egress the gateway token, EgressPolicy <a>-egress and
// ExternalSecret <a>-gw-token.
package egress
