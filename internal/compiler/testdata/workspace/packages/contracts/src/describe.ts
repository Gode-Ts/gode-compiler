import type { Item } from "./item.ts"

function describeItem(item: Item): string {
  return "#" + item.id + " " + item.title
}

const version = "1"

// A class whose static method another package types with typeof.
export class Registry {
  static format(id: string): string {
    return "item/" + id
  }
}

export { describeItem as describe, version }
