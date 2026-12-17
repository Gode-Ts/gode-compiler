import { wire, describe } from "@demo/contracts"
import type { Item as WireItem } from "@demo/contracts"
import { SlugError, slugify } from "tinyslug"

export { strictSlug } from "./strict.ts"

// The domain's own Item, which the contracts' shares a name with.
export type Item = { id: string; title: string; done: boolean; slug: string }

let created = 0

export function createItem(title: string): Item {
  created += 1
  const t = title.trim()
  return { id: String(created), title: t, done: false, slug: slugify(t) }
}

export function complete(item: Item): Item {
  return { ...item, done: true }
}

export function toWire(item: Item): WireItem {
  return wire(item.id, item.title)
}

export function label(item: Item): string {
  return describe(toWire(item)) + (item.done ? " ✓" : "")
}

export function slugProblem(s: string): string {
  const e = new SlugError(s)
  return e.name + ": " + e.message + " (" + e.input + ")"
}
