// Read-only sections of a stored Worker: its Endpoint URLs (UI-17) and its
// sessions (UI-56).
import type { Schemas } from '../api/client.ts'
import type { FormContext } from '../pages/kindModule.ts'
import { WorkerSessions } from '../sessions/WorkerSessions.tsx'
import { WorkerUrls } from './WorkerUrls.tsx'

export function WorkerDerived({ resource, ctx }: { resource: Schemas['WorkerResource']; ctx: FormContext<'Worker'> }) {
  return (
    <>
      <WorkerUrls resource={resource} ctx={ctx} />
      <WorkerSessions worker={resource.metadata.name} canOpen={resource.allowedActions.update} />
    </>
  )
}
