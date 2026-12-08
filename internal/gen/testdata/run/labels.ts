// Labeled loops: break and continue to a label, through switches and into
// a do...while's condition; the in operator.

function find(grid: number[][], want: number): string {
  let found = "none"
  search: for (let i = 0; i < grid.length; i++) {
    for (const v of grid[i]) {
      if (v === want) {
        found = `row ${i}`
        break search
      }
    }
  }
  return found
}
function main1(): void {
  const grid = [[1, 2], [3, 4], [5, 6]]
  console.log(find(grid, 4), find(grid, 9))
  const out: string[] = []
  rows: for (const row of grid) {
    for (const v of row) {
      if (v % 2 === 0) continue rows
      out.push(String(v))
    }
  }
  let n = 0
  outer: do {
    n++
    let k = 0
    while (true) {
      k++
      if (k > 2) continue outer
      if (n > 3) break outer
    }
  } while (n < 10)
  unused: for (let i = 0; i < 2; i++) out.push("u" + i)
  let w = 0
  loop: while (w < 5) {
    w++
    switch (w) {
      case 2:
        continue loop
      case 4:
        break loop
    }
    out.push("w" + w)
  }
  console.log(out, n, w)
}

interface Opts { name: string; port?: number; debug?: boolean }
function main2(): void {
  const rec: Record<string, number> = { a: 1, "2": 0 }
  rec["b"] = 5
  const o: Opts = { name: "x", port: 80 }
  const keys = ["a", "b", "c", "2"]
  console.log(keys.map((k) => k in rec), 2 in rec, "name" in o, "port" in o, "debug" in o)
  if (!("debug" in o)) o.debug = true
  console.log("debug" in o, o)
}

export function main(): void {
  main1()
  main2()
}
