import type { Flags, Kind, Provider } from "./model";

/** Stand-ins for the installation (Helm) values the real console reads. Prototype-only, fixed. */

export const KIND_DEFAULT_FLAGS: Readonly<Record<Kind, Flags>> = {
  Worker: { adminEdit: false, adminConnect: false, adminRelate: false },
  Prompt: { adminEdit: false, adminConnect: false, adminRelate: false },
  Model: { adminEdit: true, adminConnect: false, adminRelate: false },
  Connection: { adminEdit: true, adminConnect: false, adminRelate: false },
  GitRepository: { adminEdit: true, adminConnect: false, adminRelate: false },
  Endpoint: { adminEdit: true, adminConnect: false, adminRelate: false },
  Credential: { adminEdit: true, adminConnect: false, adminRelate: false },
};

export const ENDPOINT_DEFAULT_SIDES = { internal: true, external: false } as const;
export const INBOUND_BASE_URLS = { internal: "https://agents.internal.example.com", external: "https://api.example.com" } as const;
export const HARNESS_IMAGE = "ghcr.io/example/kagent-adk-harness:simulated";
export const CLONE_DIRECTORY_DEFAULT = "/tmp/repos/{{.Name}}";

export type FieldType = "string" | "integer" | "decimal" | "boolean" | "enum" | "json";
export interface FieldDef {
  readonly name: string;
  readonly type: FieldType;
  readonly values?: readonly string[];
  readonly default?: string | number | boolean;
  readonly required?: boolean;
}

export const COMMON_MODEL_FIELDS: readonly FieldDef[] = [
  { name: "stream", type: "boolean", default: true },
  { name: "defaultHeaders", type: "json" },
  { name: "tls.disableVerify", type: "boolean", default: false },
];

export const PROVIDER_CONFIG: Readonly<Record<Provider, { readonly label: string; readonly models: readonly string[]; readonly fields: readonly FieldDef[] }>> = {
  anthropic: {
    label: "Anthropic",
    models: ["claude-haiku-5-5", "claude-sonnet-5-5", "claude-opus-5-5", "claude-fable-5-2"],
    fields: [
      { name: "maxTokens", type: "integer", default: 8192 },
      { name: "temperature", type: "decimal" },
      { name: "topP", type: "decimal" },
      { name: "topK", type: "integer" },
      { name: "promptCaching", type: "boolean", default: false },
      { name: "cacheTTL", type: "enum", values: ["5m", "1h"], default: "5m" },
    ],
  },
  bedrock: {
    label: "Amazon Bedrock",
    models: ["anthropic.claude-sonnet-5-5-v1:0", "anthropic.claude-haiku-5-5-v1:0"],
    fields: [
      { name: "region", type: "string", required: true, default: "us-east-1" },
      { name: "additionalModelRequestFields", type: "json" },
      { name: "promptCaching", type: "boolean", default: false },
      { name: "cacheTTL", type: "enum", values: ["5m", "1h"], default: "5m" },
      { name: "guardrail.identifier", type: "string" },
      { name: "guardrail.version", type: "string" },
      { name: "guardrail.trace", type: "enum", values: ["disabled", "enabled", "enabled_full"], default: "disabled" },
      { name: "readTimeout", type: "integer", default: 1800 },
      { name: "connectTimeout", type: "integer" },
    ],
  },
  openai: {
    label: "OpenAI",
    models: ["gpt-5.6", "gpt-5.6-mini"],
    fields: [
      { name: "organization", type: "string" },
      { name: "temperature", type: "decimal" },
      { name: "maxTokens", type: "integer" },
      { name: "maxCompletionTokens", type: "integer" },
      { name: "topP", type: "decimal" },
      { name: "frequencyPenalty", type: "decimal" },
      { name: "presencePenalty", type: "decimal" },
      { name: "seed", type: "integer" },
      { name: "n", type: "integer" },
      { name: "timeout", type: "integer", default: 1800 },
      { name: "reasoningEffort", type: "enum", values: ["none", "minimal", "low", "medium", "high", "xhigh"] },
      { name: "apiFormat", type: "enum", values: ["chatCompletions", "responses"], default: "chatCompletions" },
    ],
  },
};

export function modelFieldDefs(provider: Provider): readonly FieldDef[] {
  return [...COMMON_MODEL_FIELDS, ...PROVIDER_CONFIG[provider].fields];
}

/** Credential types a credentialRef slot accepts (null = any type). */
export const MODEL_CREDENTIAL_TYPES = ["api-key", "bearer-token"] as const;
export const ENDPOINT_CREDENTIAL_TYPE = { webhook: "webhook-shared-secret", "bearer-token": "bearer-token" } as const;
export const ENDPOINT_MODES = { open: ["async", "sync", "sync-streaming"], "bearer-token": ["async", "sync", "sync-streaming"], webhook: ["async"] } as const;
