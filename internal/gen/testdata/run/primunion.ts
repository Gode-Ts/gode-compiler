// Unions of string, number and boolean: typeof narrows them, both ways;
// they print, compare and serialize as JavaScript values do.
type Cell = string | number
type Flag = string | number | boolean | null

function fmt(c: Cell): string {
  return typeof c === "number" ? c.toFixed(2) : c.toUpperCase()
}

function width(c: Cell): number {
  if (typeof c === "string") {
    return c.length
  }
  return String(c).length
}

function describe(f: Flag): string {
  if (f === null) return "none"
  if (typeof f === "boolean") return f ? "yes" : "no"
  if (typeof f === "number") return "#" + f
  return `"${f}"`
}

function parse(s: string): Cell {
  const n = Number(s)
  return Number.isNaN(n) ? s : n
}

export function main(): void {
  const row: Cell[] = ["north", 12, 9.5, "x"]
  console.log(row.map(fmt), row.map(width), row)
  console.log(`${row[1]} and ${row[0]}`, "v=" + row[2], String(row[3]), JSON.stringify(row))
  const flags: Flag[] = [true, 0, "", null, "on", 1.5]
  console.log(flags.map(describe).join(", "))
  let c: Cell = 1
  console.log(c === 1, c === "1", c !== 2)
  c = "one"
  console.log(c, typeof c, ["7", "x", "3.25"].map(parse))
  const total = row.reduce((n: number, v) => (typeof v === "number" ? n + v : n), 0)
  console.log(total, row.filter((v) => typeof v === "string").length)
  const m = new Map<string, Cell>([["a", 1], ["b", "two"]])
  console.log(m, m.get("b"))
}
