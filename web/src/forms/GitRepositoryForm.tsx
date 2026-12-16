// GitRepository form (UI-18, FR-110, FR-113, FR-213-FR-217, 00 §20.6-§20.12):
// name (independent of the repository name in the URL), one remote URL, and
// an optional credential with its scheme (Bearer; Basic with a user name;
// Custom header with header name and format). No origins, rules, methods or
// clone-directory inputs; the clone directory is shown read-only. Admin
// relate locks the credential block only, never the URL (UI-37). Ported from
// prototype/devconsole/src/client/forms/egress.ts.
import { useId } from 'react'
import { CredentialSlot, type CredentialSlotValue } from '../components/CredentialSlot.tsx'
import { Checkbox, Row, UrlField } from '../components/inputs.tsx'
import type { KindFormProps } from '../pages/kindModule.ts'
import { SCHEMES, type Scheme } from './gitrepositoryModel.ts'

/** FR-217: nothing is auto-filled from the host. */
export const PROVIDER_HINT =
  'GitHub → Basic, username x-access-token; GitLab → Basic, username oauth2 (or Custom header PRIVATE-TOKEN); Bitbucket Cloud → Basic, username x-token-auth'

/** FR-113: always shown. */
export const BRANCH_REMINDER =
  'Reminder: configure branch rules in the repository and/or scope the token to what agents need (for example read-only if agents must not push). The token decides whether agents can push.'

export interface State {
  readonly url: string | undefined
  readonly useAuth: boolean
  readonly credential: CredentialSlotValue
  readonly adminRelate: boolean
  readonly scheme: Scheme
  readonly username: string
  readonly headerName: string
  readonly format: string
}

export function GitRepositoryForm({ state, setState, ctx }: KindFormProps<'GitRepository', State>) {
  const urlId = useId()
  const schemeId = useId()
  const userId = useId()
  const headerId = useId()
  const formatId = useId()
  const locked = state.adminRelate && !ctx.canEditRelate
  const original = ctx.resource?.spec.auth?.credentialRef?.name
  const root = ctx.session.config.gitCloneRoot.replace(/\/+$/, '')
  return (
    <>
      <Row label="Remote URL" required htmlFor={urlId}>
        <UrlField
          id={urlId}
          className="wide"
          required
          placeholder="github.com/acme/widgets"
          value={state.url}
          onChange={(url) => setState({ ...state, url })}
        />
        <p className="hint">
          The host and repository path, e.g. github.com/acme/widgets or bitbucket.org/team/repo. A trailing .git is optional.
        </p>
      </Row>
      <Row label="Clone directory">
        <code aria-label="Clone directory">{`${root}/${ctx.name === '' ? '<name>' : ctx.name}`}</code>
        <p className="hint">
          Set for the installation; each GitRepository is cloned into a folder named after its name above, which need not match
          the repository name on the remote.
        </p>
      </Row>
      <p className="reminder">{BRANCH_REMINDER}</p>
      <div className="subsection" role="group" aria-label="GitRepository credential">
        <h4>Credential</h4>
        <Checkbox checked={state.useAuth} disabled={locked} onChange={(useAuth) => setState({ ...state, useAuth })}>
          Send a credential (needed for a private repository)
        </Checkbox>
        {state.useAuth && (
          <Row label="Credential" required>
            <CredentialSlot
              value={state.credential}
              onChange={(credential) => setState({ ...state, credential })}
              adminRelate={state.adminRelate}
              onAdminRelateChange={(adminRelate) => setState({ ...state, adminRelate })}
              canEditRelate={ctx.canEditRelate}
              isAdmin={ctx.isAdmin}
              credentials={ctx.lists.Credential ?? []}
              allowedTypes={null}
              originalName={original}
              storedSecret={ctx.resource?.spec.auth?.secretRef !== undefined}
              disabled={!ctx.editable}
            >
              <Row label="Scheme" required htmlFor={schemeId}>
                <select id={schemeId} value={state.scheme} onChange={(e) => setState({ ...state, scheme: e.target.value as Scheme })}>
                  {SCHEMES.map((s) => (
                    <option key={s.value} value={s.value}>
                      {s.label}
                    </option>
                  ))}
                </select>
                <p className="hint">{PROVIDER_HINT}</p>
              </Row>
              {state.scheme === 'basic' && (
                <Row label="Username" required htmlFor={userId}>
                  <input
                    id={userId}
                    type="text"
                    className="mono"
                    autoCapitalize="off"
                    placeholder="x-access-token"
                    required
                    value={state.username}
                    onChange={(e) => setState({ ...state, username: e.target.value })}
                  />
                  <p className="hint">Sent with the token as the password: Authorization: Basic base64(username:token).</p>
                </Row>
              )}
              {state.scheme === 'header' && (
                <>
                  <Row label="Header name" required htmlFor={headerId}>
                    <input
                      id={headerId}
                      type="text"
                      className="mono"
                      placeholder="PRIVATE-TOKEN"
                      required
                      value={state.headerName}
                      onChange={(e) => setState({ ...state, headerName: e.target.value })}
                    />
                  </Row>
                  <Row label="Format" htmlFor={formatId}>
                    <input
                      id={formatId}
                      type="text"
                      className="mono"
                      placeholder="{{value}}"
                      value={state.format}
                      onChange={(e) => setState({ ...state, format: e.target.value })}
                    />
                    <p className="hint">Must end with exactly one {'{{value}}'}, which is replaced by the token.</p>
                  </Row>
                </>
              )}
            </CredentialSlot>
          </Row>
        )}
      </div>
    </>
  )
}
