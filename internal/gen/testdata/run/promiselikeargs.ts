class Delegate {
  constructor(private readonly rows: { id: string; done: boolean }[]) {}

  async updateMany(where: { id: string }): Promise<{ count: number }> {
    let count = 0
    for (const r of this.rows) {
      if (r.id === where.id) {
        r.done = true
        count++
      }
    }
    return { count }
  }
}

async function changedOne(change: PromiseLike<{ count: number }>, id: string): Promise<string> {
  const result = await change
  return result.count === 1 ? `changed ${id}` : `lost ${id}`
}

export async function main(): Promise<void> {
  const db = { task: new Delegate([{ id: "a", done: false }]) }
  console.log(await changedOne(db.task.updateMany({ id: "a" }), "a"))
  console.log(await changedOne(db.task.updateMany({ id: "b" }), "b"))
}
