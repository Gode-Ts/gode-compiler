import type { Item } from "./item.ts"

function describeItem(item: Item): string {
  return "#" + item.id + " " + item.title
}

const version = "1"

export { describeItem as describe, version }
