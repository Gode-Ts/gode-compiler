// A repository's methods of @Transactional, as Zentra runs them: the
// body in this.prisma.$transaction(fn, options), its models read from the
// transaction, the client's own ($) members and the other methods'
// models from the client.
import { Transactional, ZentraRepository } from "@zentra-os/decorators"

interface NoteRow {
  id: string
  via: string
}

class NoteDelegate {
  constructor(private readonly via: string) {}

  async findFirst(args: { where: { id: string } }): Promise<NoteRow | null> {
    console.log("findFirst", args.where.id, "on", this.via)
    return args.where.id === "missing" ? null : { id: args.where.id, via: this.via }
  }
}

class FakeTransaction {
  readonly note = new NoteDelegate("tx")
}

class FakeClient {
  readonly note = new NoteDelegate("client")
  transactions = 0

  async $transaction<T>(run: (tx: FakeTransaction) => Promise<T>, options?: { maxWait?: number; timeout?: number }): Promise<T> {
    this.transactions++
    console.log("begin", options?.maxWait ?? "-", options?.timeout ?? "-")
    try {
      const result = await run(new FakeTransaction())
      console.log("commit")
      return result
    } catch (error) {
      console.log("rollback")
      throw error
    }
  }

  async $queryRaw(sql: string): Promise<number> {
    console.log("queryRaw", sql)
    return 1
  }
}

export const noteTransactionOptions = { maxWait: 5_000, timeout: 15_000 } as const

@ZentraRepository("notes.repository")
class NoteRepository {
  constructor(private readonly prisma: FakeClient) {}

  @Transactional(noteTransactionOptions)
  async find(id: string): Promise<NoteRow | null> {
    const ping = await this.prisma.$queryRaw("select 1")
    const row = await this.prisma.note.findFirst({ where: { id } })
    return row ? { ...row, id: row.id + ":" + ping } : null
  }

  @Transactional()
  async failing(id: string): Promise<string> {
    await this.prisma.note.findFirst({ where: { id } })
    throw new Error("note " + id + " is locked")
  }

  async plain(id: string): Promise<NoteRow | null> {
    return this.prisma.note.findFirst({ where: { id } })
  }
}

export async function main(): Promise<void> {
  const client = new FakeClient()
  const repo = new NoteRepository(client)
  console.log(JSON.stringify(await repo.find("n1")))
  console.log(JSON.stringify(await repo.find("missing")))
  try {
    await repo.failing("n2")
  } catch (error) {
    console.log("caught", (error as Error).message)
  }
  console.log(JSON.stringify(await repo.plain("n3")))
  console.log("transactions", client.transactions)
}
