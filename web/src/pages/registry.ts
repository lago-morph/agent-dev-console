// Kind forms plugged into the object page (one bead per kind adds its module).
import type { Kind } from '../api/kinds.ts'
import { connectionModule } from '../forms/connection.ts'
import { credentialModule } from '../forms/credential.ts'
import { endpointModule } from '../forms/endpoint.ts'
import { gitRepositoryModule } from '../forms/gitrepository.ts'
import { modelModule } from '../forms/model.ts'
import { promptModule } from '../forms/prompt.ts'
import { workerModule } from '../forms/worker.ts'
import type { AnyKindModule } from './kindModule.ts'

export const KIND_MODULES: Partial<Record<Kind, AnyKindModule>> = {
  Prompt: promptModule,
  Credential: credentialModule,
  Model: modelModule,
  Worker: workerModule,
  Connection: connectionModule,
  GitRepository: gitRepositoryModule,
  Endpoint: endpointModule,
}
