import { z } from "zod";

/**
 * The simulated console's object model (prototype only; see the design docs for the real one).
 * Every object is { id, kind, name, spec }. References hold object ids. Credential values are
 * stored apart from the spec and never returned in lists.
 */

export const KINDS = ["Worker", "Prompt", "Model", "Connection", "GitRepository", "Endpoint", "Credential"] as const;
export type Kind = (typeof KINDS)[number];
export const kindSchema = z.enum(KINDS);

export const GROUPS = ["admin", "user"] as const;
export type Group = (typeof GROUPS)[number];
export const groupSchema = z.enum(GROUPS);

export const NAME_PATTERN = /^[a-z0-9]([-a-z0-9]*[a-z0-9])?$/;
export const nameSchema = z.string().max(63).regex(NAME_PATTERN, "must be a DNS label: lowercase letters, digits and '-'");

export const flagsSchema = z.object({
  adminEdit: z.boolean(),
  adminConnect: z.boolean(),
  adminRelate: z.boolean(),
});
export type Flags = z.infer<typeof flagsSchema>;

export const refSchema = z.object({ id: z.string().min(1).max(64) });
export type Ref = z.infer<typeof refSchema>;

export const secretKeyRefSchema = z.object({
  name: z.string().min(1).max(253).regex(/^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$/, "must be a Kubernetes Secret name"),
  key: z.string().min(1).max(253).regex(/^[-._a-zA-Z0-9]+$/, "must be a Secret key"),
});
export type SecretKeyRef = z.infer<typeof secretKeyRefSchema>;

const description = z.string().max(2000).optional();

// ---------- Credential ----------
export const CREDENTIAL_TYPES = ["api-key", "bearer-token", "webhook-shared-secret", "generic"] as const;
export type CredentialType = (typeof CREDENTIAL_TYPES)[number];
export const credentialSpecSchema = z.object({
  description,
  permissions: flagsSchema,
  type: z.enum(CREDENTIAL_TYPES),
  valueVersion: z.number().int().min(1).optional(),
});
export type CredentialSpec = z.infer<typeof credentialSpecSchema>;

// ---------- Model ----------
export const PROVIDERS = ["anthropic", "bedrock", "openai"] as const;
export type Provider = (typeof PROVIDERS)[number];
export const fieldValueSchema = z.union([z.string().max(4000), z.number(), z.boolean()]);
export const modelSpecSchema = z.object({
  description,
  permissions: flagsSchema,
  provider: z.enum(PROVIDERS),
  modelId: z.string().min(1).max(200),
  baseUrl: z.string().max(2000).regex(/^https?:\/\/\S+$/, "must be an http(s) URL"),
  credentialRef: refSchema.optional(),
  secretRef: secretKeyRefSchema.optional(),
  fields: z.record(z.string().max(100), fieldValueSchema).optional(),
});
export type ModelSpec = z.infer<typeof modelSpecSchema>;

// ---------- Connection / GitRepository egress ----------
export const HTTP_METHODS = ["GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "CONNECT", "TRACE"] as const;
export const credentialBindingSchema = z.object({
  credentialRef: refSchema.optional(),
  secretRef: secretKeyRefSchema.optional(),
  in: z.enum(["header", "query"]),
  name: z.string().min(1).max(200).regex(/^[A-Za-z0-9!#$%&'*+.^_|~-]+$/, "must be a header or query name"),
  format: z.string().max(500).regex(/^[^{}]*\{\{value\}\}$/, "must end with exactly one {{value}}"),
});
export type CredentialBinding = z.infer<typeof credentialBindingSchema>;
export const egressRuleSchema = z.object({
  name: nameSchema,
  pathMatch: z.enum(["Prefix", "Exact"]),
  path: z.string().max(2000).regex(/^\/[A-Za-z0-9._~!$&'()*+,;=:@%/-]*$/, "must start with / and use URL path characters"),
  methods: z.array(z.enum(HTTP_METHODS)).min(1).max(9),
  credentialBinding: credentialBindingSchema.optional(),
});
export type EgressRule = z.infer<typeof egressRuleSchema>;
export const egressOriginSchema = z.object({
  name: nameSchema,
  origin: z.string().max(300).regex(/^https:\/\/[a-z0-9]([-a-z0-9.]*[a-z0-9])?(:[0-9]{1,5})?$/, "must be https://host[:port] with no path"),
  rules: z.array(egressRuleSchema).min(1).max(50),
});
export type EgressOrigin = z.infer<typeof egressOriginSchema>;
export const egressSchema = z.object({ origins: z.array(egressOriginSchema).min(1).max(20) });

export const connectionSpecSchema = z.object({ description, permissions: flagsSchema, egress: egressSchema });
export type ConnectionSpec = z.infer<typeof connectionSpecSchema>;

export const gitRepositorySpecSchema = z.object({
  description,
  permissions: flagsSchema,
  url: z.string().max(2000).regex(/^https:\/\/[a-z0-9.-]+(:[0-9]{1,5})?\/[A-Za-z0-9._/-]+$/, "must be an HTTPS git URL without credentials or query"),
  egress: egressSchema,
  cloneInstructions: z.object({ directory: z.string().max(500).regex(/^\/[A-Za-z0-9._/-]+$/, "must be an absolute path").optional() }).optional(),
});
export type GitRepositorySpec = z.infer<typeof gitRepositorySpecSchema>;

// ---------- Prompt ----------
export const PROMPT_MAX_BYTES = 65536;
export const promptSpecSchema = z.object({
  description,
  permissions: flagsSchema,
  text: z.string().min(1).max(PROMPT_MAX_BYTES),
  format: z.enum(["markdown", "plain"]).optional(),
});
export type PromptSpec = z.infer<typeof promptSpecSchema>;

// ---------- Worker ----------
export const promptChainItemSchema = z.object({ promptRef: refSchema.optional(), text: z.string().min(1).max(PROMPT_MAX_BYTES).optional() });
export type PromptChainItem = z.infer<typeof promptChainItemSchema>;
export const workerSpecSchema = z.object({
  description,
  permissions: flagsSchema,
  systemPrompt: z.array(promptChainItemSchema).max(50),
  modelRefs: z.array(refSchema).max(50),
  connectionRefs: z.array(refSchema).max(50),
  gitRepositoryRefs: z.array(refSchema).max(50),
  endpointRefs: z.array(refSchema).max(50),
});
export type WorkerSpec = z.infer<typeof workerSpecSchema>;

// ---------- Endpoint ----------
export const ENDPOINT_TYPES = ["open", "webhook", "bearer-token"] as const;
export type EndpointType = (typeof ENDPOINT_TYPES)[number];
export const RESERVED_ENDPOINT_NAMES = ["healthz", "livez", "readyz", "metrics"] as const;
export const FORBIDDEN_INCLUDE_HEADERS = ["authorization", "proxy-authorization", "cookie", "webhook-signature", "x-hub-signature-256"] as const;
export const endpointSpecSchema = z.object({
  description,
  permissions: flagsSchema,
  type: z.enum(ENDPOINT_TYPES),
  credentialRef: refSchema.optional(),
  secretRef: secretKeyRefSchema.optional(),
  internal: z.boolean(),
  external: z.boolean(),
  webhook: z
    .object({
      externalConfigUrl: z.string().max(2000).regex(/^https:\/\/\S+$/, "must be an https URL").optional(),
      payload: z.object({ includeHeaders: z.array(z.string().min(1).max(200)).max(50).optional(), preamble: z.string().max(4000).optional() }).optional(),
    })
    .optional(),
});
export type EndpointSpec = z.infer<typeof endpointSpecSchema>;

export const specSchemas = {
  Worker: workerSpecSchema,
  Prompt: promptSpecSchema,
  Model: modelSpecSchema,
  Connection: connectionSpecSchema,
  GitRepository: gitRepositorySpecSchema,
  Endpoint: endpointSpecSchema,
  Credential: credentialSpecSchema,
} as const;

export interface SpecByKind {
  Worker: WorkerSpec;
  Prompt: PromptSpec;
  Model: ModelSpec;
  Connection: ConnectionSpec;
  GitRepository: GitRepositorySpec;
  Endpoint: EndpointSpec;
  Credential: CredentialSpec;
}

export type ConsoleObject = {
  [K in Kind]: { readonly id: string; readonly kind: K; readonly name: string; readonly spec: SpecByKind[K]; readonly createdAt: number; readonly updatedAt: number };
}[Kind];

export type ObjectOf<K extends Kind> = Extract<ConsoleObject, { kind: K }>;

/** A create or update request: the name, the spec, and (for a Credential) an optional new value. */
export const writeRequestSchema = z.object({
  name: z.string().max(200),
  spec: z.record(z.string(), z.unknown()),
  value: z.string().max(10000).optional(),
});
export type WriteRequest = z.infer<typeof writeRequestSchema>;
