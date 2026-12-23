// A program of a pnpm workspace: its packages compiled with it.
import { createItem, complete, label, slugProblem, strictSlug, toWire } from "@demo/domain"
import type { Item } from "@demo/domain"
import { describe, version, Registry } from "@demo/contracts"
import type { Item as WireItem } from "@demo/contracts"
import errorCode, { notFound } from "@demo/contracts/errors"
import { failure, success, toProductId } from "@ext/core"
import type { JsonValue, ProductId } from "@ext/core"

function show(id: ProductId): string {
  return "<" + id + ">"
}

function created(id: ProductId, tags: string[]) {
  const r = success({ id: id, tags: tags, count: tags.length })
  return r.ok ? r.data.id + " " + r.data.count : "?"
}

// typeof of a static method of a class of another package.
interface Formats {
  readonly format?: typeof Registry.format
}

function formatted(f: Formats, id: string): string {
  const format = f.format ?? Registry.format
  return format(id)
}

function titles(items: Item[]): string[] {
  return items.map((i) => i.title)
}

export function main(): void {
  const a = createItem("  Revisar el contrato ")
  const b = complete(createItem("Publicar v2!"))
  const items: Item[] = [a, b]
  const w: WireItem = toWire(b)
  console.log(titles(items), a.slug, b.slug, b.done)
  console.log(label(a), "|", label(b), "|", describe(w), version)
  console.log(notFound(a.id), errorCode("missing"), JSON.stringify(w))
  const id = toProductId("  zentra ")
  console.log(show(id), id.length, created(id, ["a", "b"]))
  const f = failure({ code: "E_GONE", message: "no está" }, ["ojo"])
  console.log(f.ok, f.ok ? "" : f.error.code + ": " + f.error.message, f.warnings)
  const raw: JsonValue = JSON.parse("{\"n\": [1, \"dos\", null]}")
  console.log(JSON.stringify(raw))
  console.log(slugProblem("¿?"), strictSlug("Hola Mundo"))
  console.log(formatted({}, "7"), formatted({ format: (id) => "#" + id }, "8"))
  try {
    strictSlug("!!!")
  } catch (e) {
    console.log("slug:", (e as Error).message)
  }
  try {
    toProductId("   ")
  } catch (e) {
    console.log("error:", (e as Error).message)
  }
}
