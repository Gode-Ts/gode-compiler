interface Row {
  id: number
  label: string
}

class Rides {
  constructor(private readonly rows: Row[]) {}

  async findMany(args: { skip: number; take: number }): Promise<Row[]> {
    return this.rows.slice(args.skip, args.skip + args.take)
  }

  async count(): Promise<number> {
    return this.rows.length
  }
}

async function paginated<T>(query: {
  count: () => Promise<number>
  findMany: (args: { skip: number; take: number }) => Promise<T[]>
  page: number
  pageSize: number
}): Promise<{ total: number; items: T[] }> {
  const [total, items] = await Promise.all([query.count(), query.findMany({ skip: (query.page - 1) * query.pageSize, take: query.pageSize })])
  return { total, items }
}

export async function main(): Promise<void> {
  const rides = new Rides([1, 2, 3, 4, 5].map((id) => ({ id, label: `ride ${id}` })))
  const page = await paginated({
    count: () => rides.count(),
    findMany: ({ skip, take }) => rides.findMany({ skip, take }).then((rows) => rows.filter((r) => r.id % 2 === 0 || r.id > 3)),
    page: 2,
    pageSize: 2,
  })
  console.log(page.total, page.items.map((r) => r.label).join(","))
}
