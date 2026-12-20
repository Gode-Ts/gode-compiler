// Types declared in a function's body, two of the same name, and a tuple
// whose rest, ...unknown[], is not read.
interface Row {
  id: string
  attempts: number
}

type Page = [rows: Row[], ...unknown[]]

function fetchPage(): Page {
  return [[{ id: "a", attempts: 1 }, { id: "b", attempts: 9 }]]
}

function claim(rows: Row[]): string[] {
  type Outcome = Row | "dead-letter" | "none"
  interface Seen {
    count: number
  }
  const seen: Seen = { count: 0 }
  const out: string[] = []
  for (const row of rows) {
    const outcome: Outcome = row.attempts > 5 ? "dead-letter" : row
    seen.count++
    out.push(typeof outcome === "string" ? outcome : outcome.id)
  }
  out.push(`${seen.count}`)
  return out
}

function other(): string {
  type Outcome = { label: string }
  const o: Outcome = { label: "other" }
  return o.label
}

export function main(): void {
  const [rows] = fetchPage()
  console.log(claim(rows).join(","), other())
}
