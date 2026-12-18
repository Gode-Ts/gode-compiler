// ResultAsync of neverthrow, which gode holds as the Result it settles to:
// resultasync.out is what neverthrow 8.2.0 prints under Node (the test
// runs offline).
import { err, errAsync, ok, okAsync, Result, ResultAsync } from "neverthrow"

class NotFound extends Error {
  constructor(readonly id: string) {
    super("no existe " + id)
    this.name = "NotFound"
  }
}

type Item = { id: string; name: string; version: number }

interface ItemRepository {
  byId(id: string): ResultAsync<Item, Error>
  save(item: Item): ResultAsync<Item, Error>
}

class MemoryItems implements ItemRepository {
  private items: Item[] = [{ id: "a", name: "uno", version: 1 }]
  log: string[] = []

  byId(id: string): ResultAsync<Item, Error> {
    this.log.push("byId " + id)
    const found = this.items.find((i) => i.id === id)
    return found === undefined ? errAsync(new NotFound(id)) : okAsync(found)
  }

  save(item: Item): ResultAsync<Item, Error> {
    this.log.push("save " + item.id)
    if (item.name === "") return errAsync(new Error("nombre vacío"))
    this.items = this.items.filter((i) => i.id !== item.id).concat([item])
    return okAsync(item)
  }
}

function validate(name: string): Result<string, Error> {
  const v = name.trim()
  return v === "" ? err(new Error("nombre requerido")) : ok(v)
}

class Rename {
  constructor(private readonly repo: ItemRepository) {}

  run(id: string, name: string): ResultAsync<Item, Error> {
    return this.repo
      .byId(id)
      .andThen((item) => validate(name).map((n) => ({ ...item, name: n, version: item.version + 1 })))
      .andThen((item) => this.repo.save(item))
  }
}

function describe(r: Result<Item, Error>): string {
  return r.match(
    (i) => "ok " + i.id + " " + i.name + " v" + i.version,
    (e) => "err " + e.name + ": " + e.message,
  )
}

function total(xs: number[]): ResultAsync<number, string> {
  if (xs.length === 0) return errAsync("vacío")
  return okAsync(xs.reduce((a, b) => a + b, 0))
}

export async function main(): Promise<void> {
  const repo = new MemoryItems()
  const rename = new Rename(repo)
  console.log(describe(await rename.run("a", "  dos ")))
  console.log(describe(await rename.run("b", "tres")))
  console.log(describe(await rename.run("a", "   ")))
  console.log(repo.log.join(" | "))

  const doubled = await total([1, 2, 3]).map((n) => n * 2)
  console.log(doubled.isOk(), doubled.isOk() ? doubled.value : -1)
  const failed = await total([]).mapErr((e) => "error: " + e)
  console.log(failed.isErr(), failed.isErr() ? failed.error : "")
  console.log(await total([4, 5]).match((n) => "total " + n, (e) => "sin total: " + e))
  console.log(await total([]).unwrapOr(-1), await total([7]).unwrapOr(-1))
  const recovered = await total([]).orElse((e) => (e === "vacío" ? ok(0) : err(e)))
  console.log(recovered.isOk() ? recovered.value : -1)
  const chained = await validate("x").asyncAndThen((v) => okAsync(v + "!"))
  console.log(chained.isOk() ? chained.value : "")
  const pending: ResultAsync<number, string> = total([10])
  const settled: Result<number, string> = await pending
  console.log(settled.isOk() ? settled.value : -1)
}
