// Package ingress generates the inbound objects of the kagent Runtime Adapter
// (epic C15; docs/04 §3.7 EndpointSync, InboundSync; docs/06 §6.3-§6.5):
// per Runtime Agent the agentgateway route <a>-inbound with its policies
// (rendered by inboundpolicy), the webhook policies of an Endpoint, and the
// routing table ConfigMap adc-inbound-routes. The side routes
// adc-ep-<e>-<side> are the ingress backend point's (pkg/ingress).
package ingress
