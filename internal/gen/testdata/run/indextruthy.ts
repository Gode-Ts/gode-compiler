// An element read as a condition past the end of its array is undefined,
// so false: rows[0] ? ... : ..., in && after a null check, and in a loop.
interface Row {
  readonly id: string
}

interface Page {
  readonly rows: Row[]
}

function firstId(rows: Row[]): string {
  return rows[0] ? rows[0].id : "none"
}

function third(names: string[], nums: number[]): string {
  return `${names[2] ? names[2] : "-"} ${nums[1] ? "set" : "unset"}`
}

function pageHead(page: Page | null): string {
  return page !== null && page.rows[0] ? page.rows[0].id : "empty"
}

function drain(queue: Row[]): string[] {
  const out: string[] = []
  let i = 0
  while (queue[i]) {
    out.push(queue[i]!.id)
    i++
  }
  return out
}

export function main(): void {
  console.log(firstId([{ id: "a" }]), firstId([]))
  console.log(third(["x", "y", "z"], [0, 2]), third(["x"], [1]), third(["x", "y", ""], [1, 0]))
  console.log(pageHead(null), pageHead({ rows: [] }), pageHead({ rows: [{ id: "p" }] }))
  console.log(drain([{ id: "q1" }, { id: "q2" }]).join(","), drain([]).length)
}
