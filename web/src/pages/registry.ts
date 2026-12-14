// Kind forms plugged into the object page (one bead per kind adds its module).
import type { Kind } from '../api/kinds.ts'
import { connectionModule } from '../forms/connection.ts'
import { credentialModule } from '../forms/credential.ts'
import { gitRepositoryModule } from '../forms/gitrepository.ts'
import { modelModule } from '../forms/model.ts'
import { promptModule } from '../forms/prompt.ts'
import type { AnyKindModule } from './kindModule.ts'

export const KIND_MODULES: Partial<Record<Kind, AnyKindModule>> = {
  Prompt: promptModule,
  Credential: credentialModule,
  Model: modelModule,
  Connection: connectionModule,
  GitRepository: gitRepositoryModule,
}
