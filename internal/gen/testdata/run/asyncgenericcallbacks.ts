interface Row {
  id: number
}

class Db {
  async findMany(): Promise<Row[]> {
    return [{ id: 1 }, { id: 2 }]
  }

  async count(): Promise<number> {
    return 2
  }
}

class Repo {
  constructor(private readonly db: Db) {}

  private async read<T>(work: (db: Db) => Promise<T>): Promise<T> {
    return work(this.db)
  }

  async list(): Promise<Row[]> {
    return this.read((db) => db.findMany())
  }

  async both(): Promise<number> {
    const rows = await this.db.findMany()
    const total = await this.db.count()
    return rows.length + total
  }
}

export async function main(): Promise<void> {
  const repo = new Repo(new Db())
  console.log((await repo.list()).length, await repo.both())
}
