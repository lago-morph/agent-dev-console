import { newId } from "@lago-morph/prototype-framework";
import { KIND_DEFAULT_FLAGS } from "../shared/config";
import type { Flags, Kind, SpecByKind } from "../shared/model";
import type { Candidate } from "../shared/rules";

/** A seed object: a stored object without its timestamps (a discriminated union on `kind`). */
type Seed = Candidate;

/** One seed builder per kind, so each object literal carries a concrete kind literal. */
const SEED_MAKERS: { [K in Kind]: (id: string, name: string, spec: SpecByKind[K]) => Seed } = {
  Worker: (id, name, spec) => ({ id, kind: "Worker", name, spec }),
  Prompt: (id, name, spec) => ({ id, kind: "Prompt", name, spec }),
  Model: (id, name, spec) => ({ id, kind: "Model", name, spec }),
  Connection: (id, name, spec) => ({ id, kind: "Connection", name, spec }),
  GitRepository: (id, name, spec) => ({ id, kind: "GitRepository", name, spec }),
  Endpoint: (id, name, spec) => ({ id, kind: "Endpoint", name, spec }),
  Credential: (id, name, spec) => ({ id, kind: "Credential", name, spec }),
};

/**
 * The themed test data set (prototype only). Small but covering many combinations.
 * Themes: Models = Greek letters, Workers = mammals, Connections = gemstones, Credentials = trees,
 * Prompts = musical terms, GitRepositories = rivers, Endpoints = constellations.
 * Permission flags equal the kind defaults unless deliberately varied (see `flags`).
 * Objects are in dependency order; every Credential gets an obviously fake value.
 */
export function buildTestData(): { objects: Seed[]; values: Map<string, string> } {
  const objects: Seed[] = [];
  const values = new Map<string, string>();

  const flags = (kind: Kind, over: Partial<Flags> = {}): Flags => ({ ...KIND_DEFAULT_FLAGS[kind], ...over });
  const add = <K extends Kind>(kind: K, name: string, spec: SpecByKind[K]): string => {
    const id = newId();
    const make: (id: string, name: string, spec: SpecByKind[K]) => Seed = SEED_MAKERS[kind];
    objects.push(make(id, name, spec));
    return id;
  };
  const ref = (id: string): { id: string } => ({ id });

  // ---------- Credentials (trees) ----------
  const oak = add("Credential", "oak", {
    description: "Anthropic inference API key shared by the team's Claude models",
    permissions: flags("Credential"),
    type: "api-key",
    valueVersion: 1,
  });
  values.set(oak, "sk-ant-fake-oak-0000000000000000");
  const birch = add("Credential", "birch", {
    description: "User-managed bearer token for the draco endpoint and the PagerDuty connection",
    permissions: flags("Credential", { adminEdit: false }),
    type: "bearer-token",
    valueVersion: 2,
  });
  values.set(birch, "fake-bearer-birch-1111111111111111");
  const cedar = add("Credential", "cedar", {
    description: "Shared secret GitHub signs webhook deliveries with",
    permissions: flags("Credential"),
    type: "webhook-shared-secret",
    valueVersion: 1,
  });
  values.set(cedar, "whsec_fakeCedarAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=");
  const maple = add("Credential", "maple", {
    description: "Generic secret: base64 user:token for the internal git server, also the Slack token",
    permissions: flags("Credential"),
    type: "generic",
    valueVersion: 1,
  });
  values.set(maple, "ZmFrZS11c2VyOmZha2UtdG9rZW4=");
  const willow = add("Credential", "willow", {
    description: "Production AWS Bedrock API key; only admins may attach it",
    permissions: flags("Credential", { adminConnect: true }),
    type: "api-key",
    valueVersion: 1,
  });
  values.set(willow, "fake-bedrock-key-willow-2222222222");
  const pine = add("Credential", "pine", {
    description: "Read-only GitHub token for the acme organisation",
    permissions: flags("Credential"),
    type: "bearer-token",
    valueVersion: 1,
  });
  values.set(pine, "ghp_fakePine3333333333333333333333333333");

  // ---------- Prompts (musical terms) ----------
  const allegro = add("Prompt", "allegro", {
    description: "Base rules every engineering worker starts with",
    permissions: flags("Prompt"),
    format: "markdown",
    text: "# Ground rules\n\nYou are an engineering assistant for Acme.\n\n- Be concise.\n- Never reveal credentials or tokens.",
  });
  const legato = add("Prompt", "legato", {
    description: "Tone and style guide for written replies",
    permissions: flags("Prompt"),
    format: "plain",
    text: "Write in a friendly, plain style. Prefer short paragraphs and bullet lists over long prose.",
  });
  const staccato = add("Prompt", "staccato", {
    description: "Company security policy (admin-maintained, read-only for users)",
    permissions: flags("Prompt", { adminEdit: true }),
    format: "markdown",
    text: "## Security policy\n\nDo not send customer data to external services. Escalate suspected incidents to #security.",
  });
  const fortissimo = add("Prompt", "fortissimo", {
    description: "Incident-commander instructions; only admins may add it to a worker",
    permissions: flags("Prompt", { adminConnect: true }),
    format: "markdown",
    text: "You are the incident commander. Page the on-call engineer before taking any production action.",
  });

  // ---------- Models (Greek letters) ----------
  const alpha = add("Model", "alpha", {
    description: "Claude Sonnet with prompt caching, the general-purpose default",
    permissions: flags("Model"),
    provider: "anthropic",
    modelId: "claude-sonnet-5-5",
    baseUrl: "https://api.anthropic.com",
    credentialRef: ref(oak),
    fields: { maxTokens: 16384, promptCaching: true, cacheTTL: "1h", temperature: "0.3" },
  });
  const beta = add("Model", "beta", {
    description: "Claude Haiku for cheap, fast tasks (no provider fields set)",
    permissions: flags("Model"),
    provider: "anthropic",
    modelId: "claude-haiku-5-5",
    baseUrl: "https://api.anthropic.com",
    credentialRef: ref(oak),
  });
  const gamma = add("Model", "gamma", {
    description: "OpenAI GPT using a platform-managed Kubernetes Secret",
    permissions: flags("Model"),
    provider: "openai",
    modelId: "gpt-5.6",
    baseUrl: "https://api.openai.com/v1",
    secretRef: { name: "platform-openai", key: "api_key" },
    fields: { reasoningEffort: "medium", apiFormat: "responses", organization: "org-acme" },
  });
  const delta = add("Model", "delta", {
    description: "Claude Sonnet on Amazon Bedrock in eu-west-1 with a guardrail",
    permissions: flags("Model"),
    provider: "bedrock",
    modelId: "anthropic.claude-sonnet-5-5-v1:0",
    baseUrl: "https://bedrock-runtime.eu-west-1.amazonaws.com",
    credentialRef: ref(willow),
    fields: { region: "eu-west-1", "guardrail.identifier": "acme-default", "guardrail.version": "1", readTimeout: 900 },
  });
  const epsilon = add("Model", "epsilon", {
    description: "Claude Opus, expensive; only admins may attach it to a worker",
    permissions: flags("Model", { adminConnect: true }),
    provider: "anthropic",
    modelId: "claude-opus-5-5",
    baseUrl: "https://api.anthropic.com",
    credentialRef: ref(oak),
    fields: { maxTokens: 32768 },
  });

  // ---------- Connections (gemstones) ----------
  const ruby = add("Connection", "ruby", {
    description: "GitHub REST API, read-only on acme/widgets, token from Credential pine",
    permissions: flags("Connection"),
    egress: {
      origins: [
        {
          name: "api",
          origin: "https://api.github.com",
          rules: [
            {
              name: "repo-read",
              pathMatch: "Prefix",
              path: "/repos/acme/widgets",
              methods: ["GET", "HEAD"],
              credentialBinding: { credentialRef: ref(pine), in: "header", name: "Authorization", format: "Bearer {{value}}" },
            },
          ],
        },
      ],
    },
  });
  const sapphire = add("Connection", "sapphire", {
    description: "Slack: Web API reads and posts plus incoming webhooks (two origins, several rules)",
    permissions: flags("Connection"),
    egress: {
      origins: [
        {
          name: "web-api",
          origin: "https://slack.com",
          rules: [
            { name: "history", pathMatch: "Exact", path: "/api/conversations.history", methods: ["GET"], credentialBinding: { credentialRef: ref(maple), in: "query", name: "token", format: "{{value}}" } },
            { name: "post", pathMatch: "Exact", path: "/api/chat.postMessage", methods: ["POST"], credentialBinding: { credentialRef: ref(maple), in: "query", name: "token", format: "{{value}}" } },
          ],
        },
        {
          name: "hooks",
          origin: "https://hooks.slack.com",
          rules: [{ name: "incoming", pathMatch: "Prefix", path: "/services", methods: ["POST"] }],
        },
      ],
    },
  });
  const emerald = add("Connection", "emerald", {
    description: "Jira Cloud issues API, authenticated from a Kubernetes Secret",
    permissions: flags("Connection"),
    egress: {
      origins: [
        {
          name: "jira",
          origin: "https://acme.atlassian.net",
          rules: [
            {
              name: "issues",
              pathMatch: "Prefix",
              path: "/rest/api/3/issue",
              methods: ["GET", "POST", "PUT"],
              credentialBinding: { secretRef: { name: "jira-basic", key: "auth" }, in: "header", name: "Authorization", format: "Basic {{value}}" },
            },
          ],
        },
      ],
    },
  });
  const topaz = add("Connection", "topaz", {
    description: "PagerDuty events API; its credential binding is locked by an admin",
    permissions: flags("Connection", { adminRelate: true }),
    egress: {
      origins: [
        {
          name: "events",
          origin: "https://events.pagerduty.com",
          rules: [
            {
              name: "enqueue",
              pathMatch: "Exact",
              path: "/v2/enqueue",
              methods: ["POST"],
              credentialBinding: { credentialRef: ref(birch), in: "header", name: "Authorization", format: "Token token={{value}}" },
            },
          ],
        },
      ],
    },
  });

  // ---------- GitRepositories (rivers) ----------
  const basic = { credentialRef: ref(maple), in: "header" as const, name: "Authorization", format: "Basic {{value}}" };
  const amazon = add("GitRepository", "amazon", {
    description: "Public acme/widgets on GitHub, clone and fetch only",
    permissions: flags("GitRepository"),
    url: "https://github.com/acme/widgets.git",
    egress: {
      origins: [
        {
          name: "git",
          origin: "https://github.com",
          rules: [
            { name: "info-refs", pathMatch: "Exact", path: "/acme/widgets.git/info/refs", methods: ["GET"] },
            { name: "upload-pack", pathMatch: "Exact", path: "/acme/widgets.git/git-upload-pack", methods: ["POST"] },
          ],
        },
      ],
    },
  });
  const danube = add("GitRepository", "danube", {
    description: "Private deploy repo on the internal git server; pushes allowed",
    permissions: flags("GitRepository"),
    url: "https://git.example.com/platform/deploy.git",
    egress: {
      origins: [
        {
          name: "git",
          origin: "https://git.example.com",
          rules: [
            { name: "info-refs", pathMatch: "Exact", path: "/platform/deploy.git/info/refs", methods: ["GET"], credentialBinding: basic },
            { name: "upload-pack", pathMatch: "Exact", path: "/platform/deploy.git/git-upload-pack", methods: ["POST"], credentialBinding: basic },
            { name: "receive-pack", pathMatch: "Exact", path: "/platform/deploy.git/git-receive-pack", methods: ["POST"], credentialBinding: basic },
          ],
        },
      ],
    },
    cloneInstructions: { directory: "/workspace/deploy" },
  });
  const nile = add("GitRepository", "nile", {
    description: "Private GitLab runbooks, read-only, token from a Kubernetes Secret",
    permissions: flags("GitRepository"),
    url: "https://gitlab.com/acme/runbooks.git",
    egress: {
      origins: [
        {
          name: "gitlab",
          origin: "https://gitlab.com",
          rules: [
            { name: "info-refs", pathMatch: "Exact", path: "/acme/runbooks.git/info/refs", methods: ["GET"], credentialBinding: { secretRef: { name: "gitlab-runbooks", key: "basic" }, in: "header", name: "Authorization", format: "Basic {{value}}" } },
            { name: "upload-pack", pathMatch: "Exact", path: "/acme/runbooks.git/git-upload-pack", methods: ["POST"], credentialBinding: { secretRef: { name: "gitlab-runbooks", key: "basic" }, in: "header", name: "Authorization", format: "Basic {{value}}" } },
          ],
        },
      ],
    },
  });

  // ---------- Endpoints (constellations) ----------
  const orion = add("Endpoint", "orion", {
    description: "Open endpoint on the internal side only (the default)",
    permissions: flags("Endpoint"),
    type: "open",
    internal: true,
    external: false,
  });
  const lyra = add("Endpoint", "lyra", {
    description: "GitHub webhook receiver, external, signed with Credential cedar",
    permissions: flags("Endpoint"),
    type: "webhook",
    credentialRef: ref(cedar),
    internal: false,
    external: true,
    webhook: {
      externalConfigUrl: "https://github.com/acme/widgets/settings/hooks",
      payload: { includeHeaders: ["X-GitHub-Event", "X-GitHub-Delivery"], preamble: "A GitHub webhook event was received for acme/widgets." },
    },
  });
  const draco = add("Endpoint", "draco", {
    description: "Bearer-token endpoint on both sides, token from Credential birch",
    permissions: flags("Endpoint"),
    type: "bearer-token",
    credentialRef: ref(birch),
    internal: true,
    external: true,
  });
  const cygnus = add("Endpoint", "cygnus", {
    description: "Disabled endpoint (neither internal nor external)",
    permissions: flags("Endpoint"),
    type: "open",
    internal: false,
    external: false,
  });
  const pegasus = add("Endpoint", "pegasus", {
    description: "External bearer-token endpoint from a Kubernetes Secret; only admins may subscribe workers",
    permissions: flags("Endpoint", { adminConnect: true }),
    type: "bearer-token",
    secretRef: { name: "pegasus-ingress", key: "token" },
    internal: false,
    external: true,
  });

  // ---------- Workers (mammals) ----------
  add("Worker", "otter", {
    description: "Fully loaded PR reviewer: prompt chain, three models, connections, repos and endpoints",
    permissions: flags("Worker"),
    systemPrompt: [{ promptRef: ref(allegro) }, { promptRef: ref(legato) }, { text: "Only comment on lines changed by the pull request." }],
    modelRefs: [ref(alpha), ref(gamma), ref(delta)],
    connectionRefs: [ref(ruby), ref(sapphire), ref(emerald)],
    gitRepositoryRefs: [ref(amazon), ref(danube)],
    endpointRefs: [ref(orion), ref(lyra), ref(draco)],
  });
  add("Worker", "badger", {
    description: "Draft worker with no models yet, so it has no runtime agents",
    permissions: flags("Worker"),
    systemPrompt: [{ promptRef: ref(staccato) }, { text: "Summarise new Jira issues for the weekly report." }],
    modelRefs: [],
    connectionRefs: [ref(emerald)],
    gitRepositoryRefs: [],
    endpointRefs: [ref(orion)],
  });
  add("Worker", "lynx", {
    description: "Incident responder whose lists are locked by an admin",
    permissions: flags("Worker", { adminRelate: true }),
    systemPrompt: [{ promptRef: ref(fortissimo) }, { promptRef: ref(staccato) }],
    modelRefs: [ref(beta), ref(epsilon)],
    connectionRefs: [ref(topaz), ref(sapphire)],
    gitRepositoryRefs: [ref(nile)],
    endpointRefs: [ref(pegasus), ref(draco)],
  });
  add("Worker", "marmot", {
    description: "Admin-maintained runbook helper, read-only for users",
    permissions: flags("Worker", { adminEdit: true }),
    systemPrompt: [{ promptRef: ref(allegro) }, { text: "Answer questions using the runbooks repository." }],
    modelRefs: [ref(alpha)],
    connectionRefs: [ref(ruby)],
    gitRepositoryRefs: [ref(nile)],
    endpointRefs: [ref(orion)],
  });
  add("Worker", "hedgehog", {
    description: "Simple one-model worker subscribed only to the disabled endpoint",
    permissions: flags("Worker"),
    systemPrompt: [{ text: "Reply with a short status summary." }],
    modelRefs: [ref(beta)],
    connectionRefs: [],
    gitRepositoryRefs: [],
    endpointRefs: [ref(cygnus)],
  });

  return { objects, values };
}
