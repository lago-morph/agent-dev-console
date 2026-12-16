// The detail / create / edit page of every kind (04 §3.1; UI-3, UI-4, UI-14,
// UI-15, UI-40). It loads the object with the commit it was read at and sends
// that commit with every write (A-31). Ported from the prototype's detailPage
// (prototype/devconsole/src/client/pages.ts).
import { useEffect, useId, useState } from 'react'
import type { Schemas } from '../api/client.ts'
import { canCreate, KIND_LABELS, listObjects, type Kind } from '../api/kinds.ts'
import { createObject, deleteObject, getObject, getReferrers, setFlags, updateObject } from '../api/objects.ts'
import { useApiStatus } from '../app/apiStatus.ts'
import { ErrorBox } from '../app/ErrorBox.tsx'
import { refText } from '../app/errors.ts'
import { useFlash } from '../app/flash.ts'
import { hrefList, hrefObject } from '../app/route.ts'
import { useSession } from '../app/session.ts'
import { defaultFlags } from '../components/flags.ts'
import { DnsLabelInput, RequiredNote, Row } from '../components/inputs.tsx'
import { PermissionCheckboxes } from '../components/permissions.tsx'
import type { AnyKindModule, FormContext, Lists } from './kindModule.ts'
import { DELETE_BLOCKED_TOOLTIP, deleteConfirmText } from './objectPageText.ts'

type ObjRef = Schemas['ObjRef']

interface Loaded {
  readonly resource: Record<string, unknown> | null
  readonly commit: string
  readonly referrers: ObjRef[]
  readonly lists: Lists
  readonly extra: unknown
}

export interface ObjectPageProps {
  readonly kind: Kind
  /** null: create form. */
  readonly name: string | null
  readonly module: AnyKindModule
  /** Goes to a route, showing a one-shot message there. */
  readonly go: (hash: string, flash: string) => void
}

export function ObjectPage(props: ObjectPageProps) {
  const { kind, name } = props
  const session = useSession()
  const { attempt } = useApiStatus()
  const [loaded, setLoaded] = useState<{ ok: Loaded } | { error: unknown } | null>(null)
  const [reload, setReload] = useState(0)

  useEffect(() => {
    let live = true
    const needs = props.module.needs ?? []
    const load = async (): Promise<Loaded> => {
      const listsP = Promise.all(needs.map(async (k) => [k, (await listObjects(k)).items] as const))
      const extraP = props.module.loadExtra?.() ?? Promise.resolve(undefined)
      if (name === null) {
        const [own, lists, extra] = await Promise.all([listObjects(kind), listsP, extraP])
        return { resource: null, commit: own.commit, referrers: [], lists: Object.fromEntries(lists), extra }
      }
      const [obj, referrers, lists, extra] = await Promise.all([
        getObject(kind, name),
        getReferrers(kind, name),
        listsP,
        extraP,
      ])
      return {
        resource: obj.data as unknown as Record<string, unknown>,
        commit: obj.commit ?? obj.data.metadata.commit,
        referrers,
        lists: Object.fromEntries(lists),
        extra,
      }
    }
    load().then(
      (ok) => live && setLoaded({ ok }),
      (error: unknown) => live && setLoaded({ error }),
    )
    return () => {
      live = false
    }
  }, [kind, name, props.module, attempt, reload])

  const head = (
    <div className="page-head">
      <h2>
        {name === null ? `New ${kind}` : `${kind} `}
        {name !== null && <code>{name}</code>}
      </h2>
      <a href={hrefList(kind)}>← {KIND_LABELS[kind]}</a>
    </div>
  )
  if (name === null && !canCreate(kind, session.role, session.config)) {
    return (
      <div>
        {head}
        <p className="notice">Only an admin can create a {kind}.</p>
      </div>
    )
  }
  if (loaded === null) {
    return (
      <div>
        {head}
        <p className="muted">Loading…</p>
      </div>
    )
  }
  if ('error' in loaded) {
    return (
      <div>
        {head}
        <ErrorBox error={loaded.error} onRetry={() => setReload((n) => n + 1)} />
      </div>
    )
  }
  return (
    <div>
      {head}
      <Editor {...props} loaded={loaded.ok} />
    </div>
  )
}

function Editor({ kind, module, go, loaded }: ObjectPageProps & { loaded: Loaded }) {
  const session = useSession()
  const isAdmin = session.role === 'admin'
  const resource = loaded.resource as {
    metadata: Schemas['Metadata']
    flags: Schemas['Flags']
    spec: { description?: string }
    allowedActions: Schemas['AllowedActions']
  } | null
  const creating = resource === null
  const actions = resource?.allowedActions
  const editable = creating || actions!.update

  const flash = useFlash()
  const [name, setName] = useState(resource?.metadata.name ?? '')
  const [description, setDescription] = useState(resource?.spec.description ?? '')
  const [flags, setFlagsState] = useState<Schemas['Flags']>(
    () => resource?.flags ?? defaultFlags(kind, session.config),
  )
  const [state, setState] = useState<unknown>(() => module.init(resource, session.config, loaded.extra))
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const nameId = useId()
  const descId = useId()

  const ctx: FormContext<Kind> = {
    session,
    isAdmin,
    creating,
    editable,
    canEditRelate: creating ? isAdmin : actions!.editRelateFlags,
    resource: resource as FormContext<Kind>['resource'],
    name,
    lists: loaded.lists,
    extra: loaded.extra,
    error,
  }

  const contains = resource === null ? [] : module.contains(resource.spec)
  const blocked = contains.length > 0 || loaded.referrers.length > 0

  const save = async () => {
    setError(null)
    const confirmText = module.confirmSave?.(state) ?? null
    if (confirmText !== null && !window.confirm(confirmText)) return
    const spec = { ...module.toSpec(state), ...(description === '' ? {} : { description }) }
    setBusy(true)
    try {
      if (resource === null) {
        const body = { metadata: { name }, flags, spec, ...(module.createExtras?.(state) ?? {}) }
        const r = await createObject(kind, body, loaded.commit)
        go(hrefObject(kind, r.data.metadata.name), `${kind} '${r.data.metadata.name}' created.`)
        return
      }
      let commit = loaded.commit
      let current = resource.metadata.name
      const before = JSON.stringify({ ...module.toSpec(module.init(resource, session.config, loaded.extra)), d: resource.spec.description ?? '' })
      const after = JSON.stringify({ ...module.toSpec(state), d: description })
      const changed = before !== after || name !== current
      const flagsChanged = flags.adminEdit !== resource.flags.adminEdit || flags.adminConnect !== resource.flags.adminConnect
      let saved = false
      if (changed) {
        const metadata = { name, ...(resource.metadata.labels !== undefined ? { labels: resource.metadata.labels } : {}) }
        const r = await updateObject(kind, current, { metadata, spec }, commit)
        commit = r.commit ?? r.data.metadata.commit
        current = r.data.metadata.name
        saved = true
      }
      if (module.saveExtra !== undefined) {
        const c = await module.saveExtra(state, current, commit)
        if (c !== null) {
          commit = c
          saved = true
        }
      }
      if (flagsChanged) {
        await setFlags(kind, current, flags, commit)
        saved = true
      }
      go(hrefObject(kind, current), saved ? `${kind} '${current}' saved.` : 'No changes to save.')
    } catch (e) {
      setError(e)
      setBusy(false)
    }
  }

  const remove = async () => {
    if (resource === null) return
    setError(null)
    if (!window.confirm(deleteConfirmText(kind, resource.metadata.name))) return
    setBusy(true)
    try {
      await deleteObject(kind, resource.metadata.name, loaded.commit)
      go(hrefList(kind), `${kind} '${resource.metadata.name}' deleted.`)
    } catch (e) {
      setError(e)
      setBusy(false)
    }
  }

  const Form = module.Form
  const Derived = module.Derived
  return (
    <>
      {flash !== null && <p className="flash">{flash}</p>}
      {!editable && <p className="notice">Only an admin can edit this resource</p>}
      <section className="card">
        <fieldset className="form-fields" disabled={!editable}>
          <Row label="Name" required htmlFor={nameId}>
            <DnsLabelInput id={nameId} value={name} onChange={setName} placeholder="e.g. my-object" required />
          </Row>
          <Row label="Description" htmlFor={descId}>
            <textarea
              id={descId}
              rows={2}
              value={description}
              aria-describedby={module.descriptionHelp !== undefined ? `${descId}-help` : undefined}
              onChange={(e) => setDescription(e.target.value)}
            />
            {module.descriptionHelp !== undefined && (
              <p className="hint" id={`${descId}-help`}>
                {module.descriptionHelp}
              </p>
            )}
          </Row>
          <Form state={state} setState={setState} ctx={ctx} />
          <RequiredNote />
        </fieldset>
        <div className="actions">
          <PermissionCheckboxes
            flags={flags}
            onChange={setFlagsState}
            canChange={creating ? isAdmin : actions!.changeFlags}
            showConnect={kind !== 'Worker'}
          />
          {editable && (
            <button type="button" className="primary" disabled={busy} onClick={() => void save()}>
              {creating ? 'Create' : 'Save'}
            </button>
          )}
          {resource !== null && actions!.delete && (
            <button
              type="button"
              className="danger"
              disabled={busy || blocked}
              title={blocked ? DELETE_BLOCKED_TOOLTIP : undefined}
              onClick={() => void remove()}
            >
              Delete
            </button>
          )}
        </div>
        {error !== null && <ErrorBox error={error} />}
      </section>
      {blocked && (
        <div className="hint delete-blocked">
          <p>This object cannot be deleted while it has relationships. Remove them first.</p>
          {contains.length > 0 && (
            <>
              <p>It holds:</p>
              <ul>
                {contains.map((r) => (
                  <li key={`${r.kind}/${r.name}`}>{refText(r)}</li>
                ))}
              </ul>
            </>
          )}
          {loaded.referrers.length > 0 && (
            <>
              <p>It is used by:</p>
              <ul>
                {loaded.referrers.map((r) => (
                  <li key={`${r.kind}/${r.name}`}>{refText(r)}</li>
                ))}
              </ul>
            </>
          )}
        </div>
      )}
      {resource !== null && Derived !== undefined && (
        <Derived resource={resource as never} ctx={ctx} />
      )}
    </>
  )
}
