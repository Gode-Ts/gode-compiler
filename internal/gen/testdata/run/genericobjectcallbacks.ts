interface PaginatedResult<TRecord> {
  records: readonly TRecord[]
  total: number
}

async function executePaginatedQuery<TRecord>(input: {
  count: () => Promise<number>
  findMany: (args: { skip: number; take: number }) => Promise<TRecord[]>
  page: number
  pageSize: number
}): Promise<PaginatedResult<TRecord>> {
  const skip = (input.page - 1) * input.pageSize
  const total = await input.count()
  const records = await input.findMany({ skip, take: input.pageSize })
  return { records, total }
}

interface Row {
  id: number
}

const rows: Row[] = [{ id: 1 }, { id: 2 }, { id: 3 }]

class Store {
  async count(): Promise<number> {
    return rows.length
  }

  async findMany(args: { skip: number; take: number }): Promise<Row[]> {
    return rows.slice(args.skip, args.skip + args.take)
  }
}

const store = new Store()

export async function main(): Promise<void> {
  const page = await executePaginatedQuery({
    count: () => store.count(),
    findMany: ({ skip, take }) => store.findMany({ skip, take }),
    page: 2,
    pageSize: 2,
  })
  console.log(page.total, page.records.map((r) => r.id).join(","))
}
