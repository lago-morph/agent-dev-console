// Worker form (UI-5, UI-6, UI-7, UI-8, UI-36, FR-018, FR-058, FR-062,
// FR-077, FR-195): the system-prompt chain (Prompts and inline text, in
// order), Models with their Runtime Agents and the FR-058 note, Connections,
// GitRepositories, Endpoint subscriptions and the read-only platform harness.
// Each relationship has its own Admin relate; a locked chain entry keeps its
// move controls. Ported from prototype/devconsole/src/client/forms/worker.ts.
import { useId, useState, type ReactNode } from 'react'
import type { Schemas } from '../api/client.ts'
import type { Kind } from '../api/kinds.ts'
import { mayConnect } from '../components/flags.ts'
import { Row } from '../components/inputs.tsx'
import { AdminRelate, LOCK } from '../components/permissions.tsx'
import { FILTER_TO_HINT, Picker, type PickerItem } from '../components/Picker.tsx'
import type { FormContext, KindFormProps } from '../pages/kindModule.ts'
import { MODEL_NOTE, newKey, NO_MODELS_WARNING, runtimeAgentId, type ChainDraft, type State } from './workerModel.ts'

type Ref = Schemas['WorkerRef']
type Ctx = FormContext<'Worker'>

function ChainEntry({
  item,
  index,
  count,
  ctx,
  promptOptions,
  onChange,
  onMove,
  onRemove,
}: {
  item: ChainDraft
  index: number
  count: number
  ctx: Ctx
  promptOptions: (current: string) => { name: string; ok: boolean }[]
  onChange: (c: ChainDraft) => void
  onMove: (delta: number) => void
  onRemove: () => void
}) {
  const id = useId()
  const locked = item.adminRelate && !ctx.canEditRelate
  const n = index + 1
  return (
    <li className="chain-item" aria-label={`Entry ${n}`}>
      <div>
        {item.prompt !== undefined ? (
          <>
            <label className="muted" htmlFor={id}>
              Prompt
            </label>
            <select id={id} value={item.prompt} disabled={locked} onChange={(e) => onChange({ ...item, prompt: e.target.value })}>
              {promptOptions(item.prompt).map((o) => (
                <option key={o.name} value={o.name} disabled={!o.ok}>
                  {o.name}
                  {o.ok ? '' : ' — admin connect only'}
                </option>
              ))}
            </select>
          </>
        ) : (
          <>
            <label className="muted" htmlFor={id}>
              Inline text
            </label>
            <textarea id={id} rows={3} value={item.text ?? ''} readOnly={locked} disabled={locked} onChange={(e) => onChange({ ...item, text: e.target.value })} />
          </>
        )}
      </div>
      <div className="chain-buttons">
        <button type="button" className="small" title="Move up" aria-label={`Move entry ${n} up`} disabled={index === 0} onClick={() => onMove(-1)}>
          ↑
        </button>
        <button type="button" className="small" title="Move down" aria-label={`Move entry ${n} down`} disabled={index === count - 1} onClick={() => onMove(1)}>
          ↓
        </button>
        <button type="button" className="small danger" aria-label={`Remove entry ${n}`} disabled={locked} onClick={onRemove}>
          Remove
        </button>
        <AdminRelate checked={item.adminRelate} canEdit={ctx.canEditRelate && ctx.editable} onChange={(adminRelate) => onChange({ ...item, adminRelate })} />
      </div>
    </li>
  )
}

function ChainEditor({ state, setState, ctx }: KindFormProps<'Worker', State>) {
  const prompts = ctx.lists.Prompt ?? []
  const [original] = useState(() => new Set(state.chain.flatMap((c) => (c.prompt !== undefined ? [c.prompt] : []))))
  const promptOptions = (current: string) => {
    const opts = prompts.map((p) => ({
      name: p.metadata.name,
      ok: mayConnect(ctx.isAdmin, p.flags) || original.has(p.metadata.name) || p.metadata.name === current,
    }))
    if (current !== '' && !opts.some((o) => o.name === current)) opts.push({ name: current, ok: true })
    return opts
  }
  const available = promptOptions('').filter((o) => o.ok)
  const [toAdd, setToAdd] = useState(available[0]?.name ?? '')
  const addId = useId()
  const chain = state.chain
  const set = (next: readonly ChainDraft[]) => setState({ ...state, chain: next })
  const move = (i: number, delta: number) => {
    const j = i + delta
    if (j < 0 || j >= chain.length) return
    const next = [...chain]
    ;[next[i], next[j]] = [next[j]!, next[i]!]
    set(next)
  }
  return (
    <div className="subsection" role="group" aria-label="System prompt">
      <h4>System prompt</h4>
      <ol className="chain">
        {chain.length === 0 && <p className="hint">The system prompt is empty.</p>}
        {chain.map((item, i) => (
          <ChainEntry
            key={item.key}
            item={item}
            index={i}
            count={chain.length}
            ctx={ctx}
            promptOptions={promptOptions}
            onChange={(c) => set(chain.map((x, j) => (j === i ? c : x)))}
            onMove={(d) => move(i, d)}
            onRemove={() => set(chain.filter((_, j) => j !== i))}
          />
        ))}
      </ol>
      <div className="inline">
        <label className="muted" htmlFor={addId}>
          Prompt to add
        </label>
        <select id={addId} value={toAdd} onChange={(e) => setToAdd(e.target.value)}>
          <option value="">— choose a Prompt —</option>
          {promptOptions('').map((o) => (
            <option key={o.name} value={o.name} disabled={!o.ok} title={o.ok ? undefined : `Only an admin can attach Prompt '${o.name}' (adminConnect).`}>
              {o.name}
              {o.ok ? '' : ' — admin connect only'}
            </option>
          ))}
        </select>{' '}
        <button
          type="button"
          className="small"
          disabled={toAdd === ''}
          onClick={() => set([...chain, { key: newKey(), prompt: toAdd, adminRelate: false }])}
        >
          Add Prompt
        </button>{' '}
        <button type="button" className="small" onClick={() => set([...chain, { key: newKey(), text: '', adminRelate: false }])}>
          Add inline text
        </button>
      </div>
    </div>
  )
}

function items(kind: Kind, ctx: Ctx, extra?: (o: Schemas['EndpointResource']) => PickerItem['extra']): PickerItem[] {
  const list = (ctx.lists[kind] ?? []) as { metadata: Schemas['Metadata']; flags: Schemas['Flags']; spec: { description?: string } }[]
  return list.map((o) => ({
    name: o.metadata.name,
    description: o.spec.description,
    flags: o.flags,
    ...(extra !== undefined ? { extra: extra(o as unknown as Schemas['EndpointResource']) } : {}),
  }))
}

function endpointDetails(e: Schemas['EndpointResource']) {
  const sides = [e.spec.internal === true ? 'internal' : '', e.spec.external === true ? 'external' : ''].filter((s) => s !== '')
  return (
    <>
      <span className="badge">{e.spec.type}</span> <span className="muted small-text nowrap">{e.modes.join(', ')}</span>{' '}
      {e.enabled ? <span className="badge">{sides.join(' + ')}</span> : <span className="badge warn">Disabled</span>}
    </>
  )
}

function RefSection({
  title,
  kind,
  refs,
  field,
  state,
  setState,
  ctx,
  extra,
  children,
  filterTo = false,
}: KindFormProps<'Worker', State> & {
  title: string
  kind: Kind
  refs: readonly Ref[]
  field: 'modelRefs' | 'connectionRefs' | 'gitRepositoryRefs' | 'endpointRefs'
  extra?: (o: Schemas['EndpointResource']) => PickerItem['extra']
  children?: ReactNode
  filterTo?: boolean
}) {
  const [original] = useState(() => new Set(refs.map((r) => r.name)))
  return (
    <div className="subsection">
      <h4>{title}</h4>
      <Picker
        kind={kind}
        items={items(kind, ctx, extra)}
        selected={refs}
        onChange={(selected) => setState({ ...state, [field]: selected })}
        isAdmin={ctx.isAdmin}
        canEditRelate={ctx.canEditRelate}
        original={original}
        disabled={!ctx.editable}
        filterTo={filterTo}
      />
      {children}
    </div>
  )
}

function RuntimeAgents({ state, ctx }: { state: State; ctx: Ctx }) {
  const models = ctx.lists.Model ?? []
  return (
    <>
      <p className="small-text">Runtime Agents (one per Model):</p>
      <ul className="agents" aria-label="Runtime Agents">
        {state.modelRefs.length === 0 && <li className="warning">{NO_MODELS_WARNING}</li>}
        {state.modelRefs.map((r) => {
          const m = models.find((x) => x.metadata.name === r.name)
          return (
            <li key={r.name}>
              <code>{runtimeAgentId(ctx.name, r.name)}</code>
              {m !== undefined && (
                <>
                  {' '}
                  — API <code>{m.spec.baseUrl}</code>
                  <span className="muted">: {MODEL_NOTE}</span>
                </>
              )}
            </li>
          )
        })}
      </ul>
    </>
  )
}

export function WorkerForm(props: KindFormProps<'Worker', State>) {
  const { state, ctx } = props
  const platform = ctx.extra as Schemas['Platform'] | undefined
  return (
    <>
      <p className="hint">
        {ctx.canEditRelate
          ? 'Admin relate on an entry stops users changing or removing that entry.'
          : `Entries marked ${LOCK} Admin relate were locked by an admin: you cannot change or remove them.`}
      </p>
      <ChainEditor {...props} />
      <RefSection {...props} title="Models" kind="Model" refs={state.modelRefs} field="modelRefs">
        <RuntimeAgents state={state} ctx={ctx} />
      </RefSection>
      <RefSection {...props} title="Connections" kind="Connection" refs={state.connectionRefs} field="connectionRefs" />
      <RefSection {...props} title="GitRepositories" kind="GitRepository" refs={state.gitRepositoryRefs} field="gitRepositoryRefs" filterTo>
        <p className="hint">{FILTER_TO_HINT}</p>
      </RefSection>
      <RefSection
        {...props}
        title="Endpoints (subscriptions)"
        kind="Endpoint"
        refs={state.endpointRefs}
        field="endpointRefs"
        extra={endpointDetails}
      />
      <Row label="Harness">
        {platform !== undefined && (
          <span aria-label="Harness">
            <code>{platform.harness}</code> <code>{platform.harnessImage}</code>
          </span>
        )}
        <p className="hint">The single platform harness (read-only).</p>
      </Row>
    </>
  )
}
