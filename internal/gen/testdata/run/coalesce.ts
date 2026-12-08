// ?? on array elements: an index past the end, or not an index, reads as
// undefined; on a value that is never null it is the value.
function get(cells: string[], cols: string[], name: string): string {
  return cells[cols.indexOf(name)] ?? "-"
}
export function main(): void {
  const cols = ["a", "b", "c"]
  const row = ["1", "2"]
  console.log(get(row, cols, "a"), get(row, cols, "c"), get(row, cols, "z"))
  const ns: (number | null)[] = [1, null, 3]
  console.log(ns[0] ?? 9, ns[1] ?? 9, ns[7] ?? 9, ns[1.5] ?? 8, ns[-1] ?? 7)
  const words = "a bb ccc".split(" ")
  const widths = [10, 2]
  console.log(words.map((w, i) => w.padEnd(widths[i] ?? 4) + "|").join(""))
  const s = "x"
  console.log(s ?? "never", [[1, 2], [3]].map((r) => r[1] ?? 0))
}
