// A Zentra module run by ZentraRuntime: its handlers registered from the
// module's providers and commandHandlers, resolved with the module's DI
// and run by id.
import { ZentraCommandHandlerBase, ZentraQueryHandlerBase } from "@zentra-os/cqrs"
import {
  discoverHandlersFromProviders,
  getZentraCommandHandlerMetadata,
  getZentraQueryHandlerMetadata,
  ZentraCommandHandler,
  ZentraModule,
  ZentraQueryHandler,
  ZentraRepository,
  ZentraRuntime,
} from "@zentra-os/decorators"
import { OptionalText, RequiredText, ValidatedCommand, ValidatedQuery, ZentraCommand, ZentraQuery } from "@zentra-os/decorators/validation"
import { ResultAsync, type ResultAsync as ResultAsyncType } from "@zentra-os/result"
import { mapRepositoryError } from "@zentra-os/runtime-errors"

interface CreateNoteInput {
  tenantId: string
  title: string
}

interface NoteRecord {
  id: string
  tenantId: string
  title: string
}

const noteRepositoryToken = "notes.repository"

interface NoteRepositoryPort {
  create(input: CreateNoteInput): Promise<NoteRecord>
  list(tenantId: string | undefined): Promise<readonly NoteRecord[]>
  clear(tenantId: string): Promise<void>
}

@ZentraCommand("notes.create")
export class CreateNoteCommand extends ValidatedCommand<CreateNoteInput> {
  @RequiredText tenantId!: string
  @RequiredText title!: string
}

@ZentraCommand("notes.clear")
export class ClearNotesCommand extends ValidatedCommand<{ tenantId: string }> {
  @RequiredText tenantId!: string
}

@ZentraQuery("notes.list")
export class ListNoteQuery extends ValidatedQuery {
  @OptionalText tenantId?: string
}

const rows: NoteRecord[] = []

@ZentraRepository(noteRepositoryToken)
export class NoteRepositoryAdapter implements NoteRepositoryPort {
  async create(input: CreateNoteInput): Promise<NoteRecord> {
    if (input.title === "boom") {
      throw new Error("db down")
    }
    const row = { id: `n${rows.length + 1}`, ...input }
    rows.push(row)
    return row
  }

  async clear(tenantId: string): Promise<void> {
    for (let i = rows.length - 1; i >= 0; i--) {
      if (rows[i]?.tenantId === tenantId) {
        rows.splice(i, 1)
      }
    }
  }

  async list(tenantId: string | undefined): Promise<readonly NoteRecord[]> {
    return rows.filter((r) => tenantId === undefined || r.tenantId === tenantId)
  }
}

@ZentraCommandHandler({
  handles: CreateNoteCommand,
  id: "notes.create-note",
  inject: { repository: noteRepositoryToken },
})
export class CreateNoteCommandHandler extends ZentraCommandHandlerBase<CreateNoteCommand, NoteRecord> {
  constructor(private readonly repository: NoteRepositoryPort) {
    super()
  }

  protected handle(command: CreateNoteCommand): ResultAsyncType<NoteRecord, Error> {
    return ResultAsync.fromPromise(this.repository.create(command.toPrimitives()), mapRepositoryError)
  }
}

@ZentraQueryHandler({
  handles: ListNoteQuery,
  id: "notes.list-note",
  inject: { repository: noteRepositoryToken },
  trigger: "schedule",
})
export class ListNoteQueryHandler extends ZentraQueryHandlerBase<ListNoteQuery, readonly NoteRecord[]> {
  constructor(private readonly repository: NoteRepositoryPort) {
    super()
  }

  protected handle(query: ListNoteQuery): ResultAsyncType<readonly NoteRecord[], Error> {
    return ResultAsync.fromPromise(this.repository.list(query.toPrimitives().tenantId), mapRepositoryError)
  }
}

@ZentraCommandHandler({
  handles: ClearNotesCommand,
  id: "notes.clear-notes",
  inject: { repository: noteRepositoryToken },
})
export class ClearNotesCommandHandler extends ZentraCommandHandlerBase<ClearNotesCommand, void> {
  constructor(private readonly repository: NoteRepositoryPort) {
    super()
  }

  protected handle(command: ClearNotesCommand): ResultAsyncType<void, Error> {
    return ResultAsync.fromPromise(this.repository.clear(command.toPrimitives().tenantId), mapRepositoryError)
  }
}

// A list of handlers, as const and exported, spread both into the
// module's providers and into another module's commandHandlers.
export const noteCommandHandlers = [CreateNoteCommandHandler, ClearNotesCommandHandler] as const

const noteProviders = [NoteRepositoryAdapter, ...noteCommandHandlers, ListNoteQueryHandler] as const

@ZentraModule({
  id: "notes",
  providers: noteProviders,
})
export class NotesModule {}

@ZentraModule({
  id: "app",
  imports: [NotesModule],
  commandHandlers: [...noteCommandHandlers],
  queryHandlers: [ListNoteQueryHandler],
})
export class AppModule {}

export async function main(): Promise<void> {
  console.log(noteCommandHandlers.map((h) => h.name).join(","))
  console.log(discoverHandlersFromProviders(noteProviders, "command").map((h) => h.name).join(","))
  const runtime = ZentraRuntime.fromModule(NotesModule)
  console.log(runtime.command.list().map((h) => h.name).join(","))
  const a = await runtime.command.execute<NoteRecord>("notes.create-note", { tenantId: "t1", title: "Hola" })
  console.log(a.isOk() ? `${a.value.id} ${a.value.title}` : a.error.message)
}
