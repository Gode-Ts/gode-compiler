// Discriminated unions: switch and if narrowing, grouped and default
// cases, exhaustive switches, recursive unions, unions in properties,
// console.log and JSON of them.

type Circle = { kind: "circle"; radius: number }
type Rect = { kind: "rect"; w: number; h: number }
type Shape = Circle | Rect | { kind: "point" }

function area(s: Shape): number {
  switch (s.kind) {
    case "circle":
      return Math.PI * s.radius * s.radius
    case "rect":
      return s.w * s.h
    case "point":
      return 0
  }
}

function describe(s: Shape): string {
  if (s.kind === "circle") {
    return `circle r=${s.radius}`
  }
  if (s.kind === "point") return "a point"
  return `rect ${s.w}x${s.h}`
}

type Action =
  | { type: "add"; text: string }
  | { type: "toggle"; id: number }
  | { type: "clear" }

type Todo = { id: number; text: string; done: boolean }

function reduce(todos: Todo[], a: Action): Todo[] {
  switch (a.type) {
    case "add":
      return [...todos, { id: todos.length + 1, text: a.text, done: false }]
    case "toggle":
      return todos.map((t) => (t.id === a.id ? { ...t, done: !t.done } : t))
    default:
      return todos.filter((t) => !t.done)
  }
}

type Expr =
  | { op: "num"; value: number }
  | { op: "add"; left: Expr; right: Expr }
  | { op: "neg"; arg: Expr }

function evaluate(e: Expr): number {
  switch (e.op) {
    case "num":
      return e.value
    case "add":
      return evaluate(e.left) + evaluate(e.right)
    case "neg":
      return -evaluate(e.arg)
  }
}

export function main(): void {
  const shapes: Shape[] = [
    { kind: "circle", radius: 2 },
    { kind: "rect", w: 3, h: 4 },
    { kind: "point" },
  ]
  for (const s of shapes) {
    console.log(s.kind, area(s).toFixed(2), describe(s))
  }
  console.log(shapes)
  console.log(JSON.stringify(shapes))
  const big = shapes.filter((s) => s.kind !== "point" && area(s) > 10)
  console.log(big.length, big[0].kind)
  let todos: Todo[] = []
  const actions: Action[] = [
    { type: "add", text: "milk" },
    { type: "add", text: "eggs" },
    { type: "toggle", id: 1 },
    { type: "clear" },
  ]
  for (const a of actions) {
    todos = reduce(todos, a)
    console.log(a.type, todos)
  }
  const e: Expr = { op: "add", left: { op: "num", value: 2 }, right: { op: "neg", arg: { op: "num", value: 5 } } }
  console.log(evaluate(e), e)
  let cur: Shape = shapes[0]
  if (cur.kind === "circle") {
    console.log("radius", cur.radius)
  }
  cur = { kind: "rect", w: 1, h: 1 }
  console.log(area(cur), cur === shapes[1], shapes[0] === shapes[0])
  const maybe: Shape | null = shapes.find((s) => s.kind === "rect") ?? null
  if (maybe !== null && maybe.kind === "rect") console.log(maybe.w)
  main2()
}

type Event =
  | { kind: "click"; x: number; y: number; target?: string }
  | { kind: "key"; key: string; shift: boolean }
  | { kind: "scroll"; dy: number }

type Log = { at: number; event: Event }

function summary(ev: Event): string {
  switch (ev.kind) {
    case "click":
    case "scroll":
      return "pointer " + ev.kind
    case "key":
      return ev.shift ? ev.key.toUpperCase() : ev.key
  }
}

function onlyKeys(evs: Event[]): string {
  let out = ""
  for (const ev of evs) {
    if (ev.kind !== "key") continue
    out += ev.key
  }
  return out
}

function main2(): void {
  const logs: Log[] = [
    { at: 1, event: { kind: "click", x: 1, y: 2 } },
    { at: 2, event: { kind: "key", key: "a", shift: true } },
    { at: 3, event: { kind: "scroll", dy: -3 } },
    { at: 4, event: { kind: "key", key: "b", shift: false } },
    { at: 5, event: { kind: "click", x: 0, y: 0, target: "btn" } },
  ]
  console.log(logs.map((l) => summary(l.event)))
  console.log(onlyKeys(logs.map((l) => l.event)))
  console.log(JSON.stringify(logs))
  console.log(logs[4])
  for (const l of logs) {
    const ev = l.event
    switch (ev.kind) {
      case "click":
        console.log("click at", ev.x, ev.y, ev.target ?? "-")
        break
      default:
        console.log("other", ev.kind)
    }
  }
  const counts = new Map<string, number>()
  for (const l of logs) counts.set(l.event.kind, (counts.get(l.event.kind) ?? 0) + 1)
  console.log(counts)
}
