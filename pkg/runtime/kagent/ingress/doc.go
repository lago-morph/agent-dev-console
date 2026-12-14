// Package ingress generates the inbound objects of the kagent Runtime Adapter
// (epic C15; docs/04 §3.7 EndpointSync, InboundSync; docs/06 §6.2-§6.5): the
// side routes adc-ep-<e>-<side>, per Runtime Agent the agentgateway route
// <a>-inbound with its policies (rendered by inboundpolicy), and the routing
// table ConfigMap adc-inbound-routes.
package ingress
