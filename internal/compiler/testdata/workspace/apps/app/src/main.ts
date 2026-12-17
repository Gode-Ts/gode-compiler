// A program of a pnpm workspace: its packages compiled with it.
import { createItem, complete, label, toWire } from "@demo/domain"
import type { Item } from "@demo/domain"
import { describe, version } from "@demo/contracts"
import type { Item as WireItem } from "@demo/contracts"
import errorCode, { notFound } from "@demo/contracts/errors"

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
}
