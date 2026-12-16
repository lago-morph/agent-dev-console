import { getPlatform } from '../api/endpoints.ts'
import type { KindModule } from '../pages/kindModule.ts'
import { WorkerForm } from './WorkerForm.tsx'
import { newKey, NO_MODELS_CONFIRM, normalFilterTo, type State } from './workerModel.ts'
import { WorkerDerived } from './WorkerDerived.tsx'

const refs = (r: readonly { name: string; adminRelate?: boolean }[] | undefined) =>
  (r ?? []).map((x) => ({ name: x.name, ...(x.adminRelate === true ? { adminRelate: true } : {}) }))

/** GitRepository references keep their "filter to" path (adc-eye.1). */
const gitRefs = (r: readonly { name: string; adminRelate?: boolean; filterTo?: string }[] | undefined) =>
  (r ?? []).map((x) => {
    const f = normalFilterTo(x.filterTo)
    return { name: x.name, ...(x.adminRelate === true ? { adminRelate: true } : {}), ...(f !== undefined ? { filterTo: f } : {}) }
  })

export const workerModule: KindModule<'Worker', State> = {
  kind: 'Worker',
  needs: ['Prompt', 'Model', 'Connection', 'GitRepository', 'Endpoint'],
  loadExtra: getPlatform,
  init: (r) => ({
    chain: (r?.spec.systemPrompt ?? []).map((c) => ({
      key: newKey(),
      ...(c.promptRef !== undefined ? { prompt: c.promptRef.name } : { text: c.text ?? '' }),
      adminRelate: c.adminRelate === true,
    })),
    modelRefs: refs(r?.spec.modelRefs),
    connectionRefs: refs(r?.spec.connectionRefs),
    gitRepositoryRefs: gitRefs(r?.spec.gitRepositoryRefs),
    endpointRefs: refs(r?.spec.endpointRefs),
  }),
  toSpec: (s) => ({
    systemPrompt: s.chain.map((c) => ({
      ...(c.prompt !== undefined ? { promptRef: { name: c.prompt } } : { text: c.text ?? '' }),
      ...(c.adminRelate ? { adminRelate: true } : {}),
    })),
    modelRefs: [...s.modelRefs],
    connectionRefs: [...s.connectionRefs],
    gitRepositoryRefs: gitRefs(s.gitRepositoryRefs),
    endpointRefs: [...s.endpointRefs],
  }),
  contains: (spec) => [
    ...(spec.systemPrompt ?? []).flatMap((c) => (c.promptRef !== undefined ? [{ kind: 'Prompt' as const, name: c.promptRef.name }] : [])),
    ...(spec.modelRefs ?? []).map((r) => ({ kind: 'Model' as const, name: r.name })),
    ...(spec.connectionRefs ?? []).map((r) => ({ kind: 'Connection' as const, name: r.name })),
    ...(spec.gitRepositoryRefs ?? []).map((r) => ({ kind: 'GitRepository' as const, name: r.name })),
    ...(spec.endpointRefs ?? []).map((r) => ({ kind: 'Endpoint' as const, name: r.name })),
  ],
  confirmSave: (s) => (s.modelRefs.length === 0 ? NO_MODELS_CONFIRM : null),
  Form: WorkerForm,
  Derived: WorkerDerived,
}
