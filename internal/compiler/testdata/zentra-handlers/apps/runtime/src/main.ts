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

const noteProviders = [NoteRepositoryAdapter, CreateNoteCommandHandler, ListNoteQueryHandler, ClearNotesCommandHandler] as const

@ZentraModule({
  id: "notes",
  providers: noteProviders,
})
export class NotesModule {}

@ZentraModule({
  id: "app",
  imports: [NotesModule],
  commandHandlers: [CreateNoteCommandHandler],
  queryHandlers: [],
})
export class AppModule {}

export class PlainModule {}

export async function main(): Promise<void> {
  console.log(discoverHandlersFromProviders(noteProviders, "command").map((h) => h.name).join(","))
  console.log(discoverHandlersFromProviders(noteProviders, "query").map((h) => h.name).join(","))
  const meta = getZentraCommandHandlerMetadata(CreateNoteCommandHandler)
  console.log(meta ? `${meta.id} ${meta.kind} ${meta.trigger} ${meta.handles.name}` : "none")
  const qmeta = getZentraQueryHandlerMetadata(ListNoteQueryHandler)
  console.log(qmeta ? `${qmeta.id} ${qmeta.kind} ${qmeta.trigger}` : "none")

  const runtime = ZentraRuntime.fromModule(NotesModule)
  console.log(runtime.command.list().map((h) => h.name).join(","))
  console.log(runtime.query.list().map((h) => h.name).join(","))
  console.log(runtime.command.get("notes.create-note")?.name ?? "none")
  console.log(runtime.query.get("notes.nope")?.name ?? "none")

  const a = await runtime.command.execute<NoteRecord>("notes.create-note", { tenantId: "t1", title: "Hola" })
  console.log(a.isOk() ? `${a.value.id} ${a.value.title}` : a.error.message)
  const b = await runtime.executeCommand<NoteRecord>("notes.create-note", { tenantId: "t2", title: "Chau" })
  console.log(b.isOk() ? b.value.id : b.error.message)
  const c = await runtime.command.execute("notes.create-note", { tenantId: "t1", title: "" })
  console.log(c.isOk() ? "ok" : `${c.error.name}: ${c.error.message}`)
  const d = await runtime.command.execute("notes.create-note", { tenantId: "t1", title: "boom" })
  console.log(d.isOk() ? "ok" : `${d.error.name}: ${d.error.message}`)
  const e = await runtime.command.execute("notes.missing", {})
  console.log(e.isOk() ? "ok" : `${e.error.name}: ${e.error.message}`)
  const all = await runtime.query.execute<readonly NoteRecord[]>("notes.list-note", {})
  console.log(all.isOk() ? all.value.map((r) => r.id).join(",") : all.error.message)
  const t1 = await runtime.executeQuery<readonly NoteRecord[]>("notes.list-note", { tenantId: "t1" })
  console.log(t1.isOk() ? JSON.stringify(t1.value) : t1.error.message)

  const cleared = await runtime.command.execute<void>("notes.clear-notes", { tenantId: "t1" })
  const left = await runtime.query.execute<readonly NoteRecord[]>("notes.list-note", {})
  console.log(cleared.isOk(), left.isOk() ? left.value.map((r) => r.id).join(",") : left.error.message)

  const app = ZentraRuntime.fromModules([AppModule])
  console.log(app.command.list().map((h) => h.name).join(","))
  console.log(app.query.list().map((h) => h.name).join(",") || "(none)")
  const f = await app.command.execute<NoteRecord>("notes.create-note", { tenantId: "t3", title: "App" })
  console.log(f.isOk() ? f.value.id : f.error.message)

  const plain = ZentraRuntime.fromModule(PlainModule)
  const g = await plain.command.execute("notes.create-note", {})
  console.log(g.isOk() ? "ok" : `${g.error.name}: ${g.error.message}`)
  console.log(plain.command.list().length)
}
