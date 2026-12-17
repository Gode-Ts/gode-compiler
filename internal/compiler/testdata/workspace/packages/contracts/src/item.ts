// The wire shape of an item: the same name as the domain's Item.
export type Item = { id: string; title: string }

export function wire(id: string, title: string): Item {
  return { id, title }
}
