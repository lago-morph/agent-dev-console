// Package agent generates the kagent objects that make an agent exist (epic
// C13; docs/04 §3.7 CredentialSync, ModelSync, PromptSync, WorkerSync):
// ExternalSecret adc-cred-<cred> per consumer namespace and the PushSecret of
// a Credential (docs/06 §3.1, §3.1.1), ModelConfig adc-model-<m> (§3.2),
// prompt-library ConfigMap adc-prompt-<p> (§3.3) and, per Worker, the Agent
// and the merged AgentTemplate of every Runtime Agent and the ConfigMap
// adc-worker-<w> (§3.6, §3.6.1, §5.1).
package agent
