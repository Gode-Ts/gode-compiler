// Array callbacks of three parameters, (value, index, array), as a dedup
// filter reads them.
interface Item {
  readonly id: string
  readonly n: number
}

export function main(): void {
  const items: Item[] = [{ id: "a", n: 1 }, { id: "b", n: 2 }, { id: "a", n: 3 }]
  const unique = items.filter((p, i, a) => a.findIndex((q) => q.id === p.id) === i)
  console.log(unique.map((u) => `${u.id}${u.n}`).join(","))
  console.log(items.map((value, index, values) => `${value.id}${index}/${values.length}`).join(" "))
  console.log(chained([" a", "b ", "a", "", "c"]), chained([]))
  console.log(["b", "a", "c"].sort((left, right) => left.localeCompare(right)).join(""))
}

export function chained(raw: string[]): string {
  const ids = raw
    .map((value) => value.trim())
    .filter((value, index, values) => value !== "" && values.indexOf(value) === index)
  const seen: string[] = []
  ids.forEach((id, i, all) => seen.push(`${id}:${all.length - i}`))
  const last = ids.find((id, i, all) => i === all.length - 1)
  return `${ids.join("|")} ${seen.join(" ")} ${last ?? "-"} ${ids.some((id, i, all) => i > 0 && all[i - 1] === id)}`
}
