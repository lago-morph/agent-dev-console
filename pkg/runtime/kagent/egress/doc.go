// Package egress generates the egress objects of the kagent Runtime Adapter
// (epic C14; docs/04 §3.7 ConnectionSync, EgressGrant; docs/06 §2, §3.4,
// §3.5, §4): per used Connection and GitRepository the Service <gw>-<c> on
// the egress Gateway's pods and the agentgateway backends, hostname routes
// and credential policies; per Runtime Agent with egress the EgressPolicy
// <a>-egress listing the hostnames of its Connections and GitRepositories.
//
// Interim: the agentgateway egress goes once kagent EgressPolicy filters
// paths itself (owner decision A6, docs/00 §25); keep it self-contained here.
package egress
