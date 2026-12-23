// An object of functions as another port of some of them, whose functions
// give rows of fewer properties, as an outbox transaction as a dead-letter
// one.
interface ReplayRow {
  readonly status?: string
  readonly id: string
}

interface OutboxRow {
  readonly status: string
  readonly id: string
  readonly attempts: number
}

export interface DeadLetterTx<TRow extends ReplayRow = ReplayRow> {
  readonly deadLetter: {
    put(id: string): Promise<string>
  }
  readonly outbox: {
    find(id: string): Promise<TRow | null>
  }
}

export interface OutboxTx extends DeadLetterTx<OutboxRow> {
  readonly outbox: {
    create(id: string): Promise<OutboxRow>
    find(id: string): Promise<OutboxRow | null>
  }
}

async function moveToDeadLetter(input: { readonly client: DeadLetterTx; readonly id: string }): Promise<string> {
  const row = await input.client.outbox.find(input.id)
  return input.client.deadLetter.put(row === null ? "none" : row.id)
}

const rows = new Map<string, OutboxRow>()

const tx: OutboxTx = {
  deadLetter: { put: async (id) => "dead:" + id },
  outbox: {
    create: async (id) => {
      const row: OutboxRow = { status: "pending", id, attempts: 0 }
      rows.set(id, row)
      return row
    },
    find: async (id) => rows.get(id) ?? null,
  },
}

export async function main(): Promise<void> {
  const client = tx
  await client.outbox.create("e1")
  const first = await moveToDeadLetter({ client, id: "e1" })
  console.log(first)
  const moved = await moveToDeadLetter({ client, id: "e2" })
  console.log(moved)
}
