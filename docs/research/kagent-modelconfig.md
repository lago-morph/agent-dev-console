# kagent ModelConfig — model-specific options (Anthropic, Bedrock, OpenAI)

Source: kagent `main` @ `f5926c88536d623dcf3063a581d87322c3372a8b`, API `v1alpha3`.
Abbreviations: MC = `go/api/v1alpha3/modelconfig_types.go`; TR =
`go/core/internal/translator/adkconfig/model.go`; AG = `go/adk/pkg/agent/agent.go`;
M = `go/adk/pkg/models/`. "Used" = used by the default kagent Go ADK harness.

## Common ModelConfigSpec fields (MC:578-673)
| Field | Type / allowed | Default | Used | Cite |
|---|---|---|---|---|
| model | string, required | — | yes | MC:585 |
| provider | Anthropic, OpenAI, AzureOpenAI, Ollama, Gemini, GeminiVertexAI, AnthropicVertexAI, Bedrock, SAPAICore, Foundry, Mistral | OpenAI | yes | MC:32,620 |
| stream | *bool | true | yes | MC:594; adkconfig/builder.go:111-115 |
| apiKeySecret / apiKeySecretKey | string / string | — | yes (env) | MC:602,607 |
| tokenPassthrough | *bool | false | yes | MC:614 |
| actorJwt | *ActorJWT (≤1 of actorJwt/apiKeySecret/tokenPassthrough; not for Bedrock) | — | yes | MC:575-582 |
| defaultHeaders | map[string]string | — | yes | MC:617 |
| tls.disableVerify | bool | false | yes | MC:530-538; TR:62 |

## Anthropic — `anthropic` (MC:129-193)
| Field | Type / allowed | Default | Used | Cite |
|---|---|---|---|---|
| baseUrl | string | SDK default | yes | MC:132; M/anthropic.go:73 |
| maxTokens | int | 8192 (runtime, if 0/unset) | yes | MC:136; TR:174; M/anthropic_adk.go:19,82-86 |
| temperature | string (float) | — | yes | MC:140; M/anthropic_adk.go:108 |
| topP | string (float) | — | yes | MC:144; M/anthropic_adk.go:111 |
| topK | int | — | yes | MC:148; M/anthropic_adk.go:114 |
| promptCaching | bool | false | yes | MC:173; M/anthropic_adk.go:101-103 |
| cacheTTL | "5m" \| "1h" | "5m" | yes | MC:190-192; M/anthropic_adk.go:123 |
No thinking/effort, stopSequences or timeout field (runtime timeout 30m, M/base.go:20).

## Bedrock — `bedrock` (MC:363-435)
| Field | Type / allowed | Default | Used | Cite |
|---|---|---|---|---|
| region | string, required | AWS_REGION env | yes | MC:366; AG:392-398 |
| additionalModelRequestFields | free JSON, passed to Converse as-is | — | yes | MC:368-376; TR:467; M/bedrock.go:116,338,356 |
| promptCaching | bool | false | yes | MC:394; M/bedrock.go:290 |
| cacheTTL | "5m" \| "1h" | "5m" | yes | MC:410-412; M/bedrock.go:170 |
| guardrail.identifier | string 1-2048, required in block | — | yes | MC:437-444; M/bedrock.go:139-158 |
| guardrail.version | string 1-8, required in block | — | yes | MC:450 |
| guardrail.trace | disabled \| enabled \| enabled_full | disabled | yes | MC:453-455 |
| readTimeout | *int seconds ≥1 | 30m | yes | MC:426; AG:407 |
| connectTimeout | *int seconds ≥1 | dialer default | yes | MC:434; AG:408 |
No maxTokens/temperature/topP in the CRD; the harness never sends Converse InferenceConfig
(AG:413-420). Sampling or thinking only via `additionalModelRequestFields`.

## OpenAI — `openAI` (MC:210-296); maxTokens and maxCompletionTokens mutually exclusive (MC:209)
| Field | Type / allowed | Default | Used (chatCompletions / responses) | Cite |
|---|---|---|---|---|
| baseUrl | string | SDK default | yes / yes | MC:213; M/openai.go:84 |
| organization | string | — | **no** (env name mismatch) | MC:217; TR:138-141 |
| temperature | string (float) | — | yes / yes | MC:221 |
| maxTokens | int ≥1 | — | yes / yes | MC:229 |
| maxCompletionTokens | int ≥1 | — | yes / yes | MC:238 |
| topP | string | — | yes / yes | MC:242 |
| frequencyPenalty | string | — | yes / no | MC:246 |
| presencePenalty | string | — | yes / no | MC:250 |
| seed | *int | — | yes / no | MC:254 |
| n | *int ≥1 | — | yes / no | MC:259 |
| timeout | *int seconds | 30m | yes | MC:265; TR:127 |
| reasoningEffort | none \| minimal \| low \| medium \| high \| xhigh | — | yes / yes | MC:269,295; M/openai_adk.go:236; M/openai_responses.go:87 |
| apiFormat | chatCompletions \| responses | chatCompletions | selects path | MC:276-290; TR:134 |

Note: the separate Codex and Claude *harnesses* reject almost all of these options
(core/internal/translator/codex/compiler.go:63-64,175-239; translator/claude/compiler.go:209,241,276);
the console uses the single kagent Go ADK harness.
