// Records keep JavaScript's key order: array indexes ascending, then the
// other keys as they were added.
type Tally = { name: string, counts: Record<string, number> }

const seen: Record<string, string[]> = {}

function note(group: string, item: string): void {
  if (seen[group] === undefined) {
    seen[group] = []
  }
  seen[group].push(item)
}

export function main(): void {
  const r: Record<string, number> = { zeta: 1, alpha: 2 }
  r["mid"] = 3
  r.beta = 4
  r["10"] = 5
  r["2"] = 6
  r.zeta = 7 // an existing key keeps its place
  r["alpha"] += 10
  console.log(Object.keys(r).join(","), Object.values(r).join(","))
  console.log(JSON.stringify(r))

  const merged: Record<string, number> = { ...r, first: 0, zeta: 99 }
  console.log(Object.keys(merged).join(","), merged["zeta"], merged.first)

  note("veg", "kale")
  note("fruit", "fig")
  note("veg", "leek")
  note("1", "one")
  console.log(JSON.stringify(seen))

  const t: Tally = { name: "t", counts: {} }
  for (const w of ["b", "a", "b", "c", "a", "b"]) {
    t.counts[w] = (t.counts[w] ?? 0) + 1
  }
  console.log(JSON.stringify(t), Object.keys(t.counts).length)

  const sizes: Record<string, number> = {}
  sizes["x"] = Object.keys(sizes).length
  sizes["y"] = Object.keys(sizes).length
  console.log(JSON.stringify(sizes))
}
