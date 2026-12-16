// Form model of the Worker form.
import type { Schemas } from '../api/client.ts'

type Ref = Schemas['WorkerRef']
type GitRef = Schemas['WorkerGitRepositoryRef']

/** One system-prompt chain entry: a Prompt reference or inline text. */
export interface ChainDraft {
  /** React key (not sent). */
  readonly key: string
  readonly prompt?: string
  readonly text?: string
  readonly adminRelate: boolean
}

export interface State {
  readonly chain: readonly ChainDraft[]
  readonly modelRefs: readonly Ref[]
  readonly connectionRefs: readonly Ref[]
  readonly gitRepositoryRefs: readonly GitRef[]
  readonly endpointRefs: readonly Ref[]
}

export const newKey = (): string => crypto.randomUUID()

/** UC-8: saving a Worker without Models asks first. */
export const NO_MODELS_CONFIRM = 'No Models selected — this Worker will have no runnable agents. Save anyway?'
export const NO_MODELS_WARNING = 'No Models selected — this Worker will have no runnable agents.'
export const MODEL_NOTE = "these APIs are permitted for this Worker's agents."

/** Runtime Agent id of a Worker and a Model (FR-072). */
export const runtimeAgentId = (worker: string, model: string): string => `${worker === '' ? '<worker>' : worker}-${model}`

/**
 * A "filter to" path as stored (adc-eye.1): trimmed, without leading or
 * trailing "/"; undefined when empty.
 */
export const normalFilterTo = (v: string | undefined): string | undefined => {
  const p = (v ?? '').trim().replace(/^\/+|\/+$/g, '')
  return p === '' ? undefined : p
}
