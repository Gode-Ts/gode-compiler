// Functions whose names Go would write the same: they stay apart.
function quickAdd(n: number): number {
  return n + 1
}

function QuickAdd(n: number): string {
  return "QuickAdd " + quickAdd(n)
}

function getHtml(): string {
  return "getHtml"
}

function getHTML(): string {
  return "getHTML " + getHtml()
}

function quickAddFn(): string {
  return "quickAddFn"
}

type Point = { x: number }

function point(x: number): Point {
  return { x }
}

export function main(): void {
  console.log(quickAdd(1), QuickAdd(2), getHtml(), getHTML(), quickAddFn(), point(3).x)
  const fs = [quickAdd, (n: number) => QuickAdd(n).length]
  console.log(fs.map((f) => f(10)))
}
