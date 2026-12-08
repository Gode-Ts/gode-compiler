// A tiny expression language: tokenizer, Pratt parser, evaluator with
// closures, errors with positions, and a REPL-like driver.

type Token =
  | { kind: "num"; value: number; pos: number }
  | { kind: "id"; name: string; pos: number }
  | { kind: "op"; op: string; pos: number }
  | { kind: "eof"; pos: number }

type Expr =
  | { type: "num"; value: number }
  | { type: "var"; name: string }
  | { type: "bin"; op: string; left: Expr; right: Expr }
  | { type: "neg"; arg: Expr }
  | { type: "call"; callee: Expr; args: Expr[] }
  | { type: "fn"; params: string[]; body: Expr }
  | { type: "let"; name: string; value: Expr; body: Expr }
  | { type: "if"; cond: Expr; then: Expr; else: Expr }

type Value = number | Closure | Builtin

interface Closure {
  tag: "closure"
  params: string[]
  body: Expr
  env: Env
}

interface Builtin {
  tag: "builtin"
  name: string
  fn: (args: number[]) => number
}

class LangError extends Error {
  constructor(message: string, public pos: number) {
    super(message)
    this.name = "LangError"
  }
}

class Env {
  private vars = new Map<string, Value>()
  constructor(private parent?: Env) {}
  get(name: string): Value {
    const v = this.vars.get(name)
    if (v !== undefined) return v
    if (this.parent) return this.parent.get(name)
    throw new LangError(`unbound variable ${name}`, -1)
  }
  set(name: string, v: Value): Env {
    this.vars.set(name, v)
    return this
  }
}

function tokenize(src: string): Token[] {
  const out: Token[] = []
  let i = 0
  while (i < src.length) {
    const ch = src[i]
    if (/\s/.test(ch)) {
      i++
      continue
    }
    if (/[0-9.]/.test(ch)) {
      const m = /^\d*\.?\d+(e[+-]?\d+)?/.exec(src.slice(i))
      if (!m) throw new LangError(`bad number`, i)
      out.push({ kind: "num", value: parseFloat(m[0]), pos: i })
      i += m[0].length
      continue
    }
    if (/[a-zA-Z_]/.test(ch)) {
      const m = /^[a-zA-Z_]\w*/.exec(src.slice(i))!
      out.push({ kind: "id", name: m[0], pos: i })
      i += m[0].length
      continue
    }
    const two = src.slice(i, i + 2)
    if (["=>", "==", "<=", ">=", "!="].includes(two)) {
      out.push({ kind: "op", op: two, pos: i })
      i += 2
      continue
    }
    if ("+-*/%^(),=<>?:\\".includes(ch)) {
      out.push({ kind: "op", op: ch, pos: i })
      i++
      continue
    }
    throw new LangError(`unexpected character '${ch}'`, i)
  }
  out.push({ kind: "eof", pos: src.length })
  return out
}

const PREC: Record<string, [number, boolean]> = {
  "==": [1, false], "!=": [1, false], "<": [2, false], ">": [2, false], "<=": [2, false], ">=": [2, false],
  "+": [3, false], "-": [3, false], "*": [4, false], "/": [4, false], "%": [4, false], "^": [5, true],
}

class Parser {
  private i = 0
  constructor(private toks: Token[]) {}
  private peek(): Token {
    return this.toks[this.i]
  }
  private next(): Token {
    return this.toks[this.i++]
  }
  private isOp(op: string): boolean {
    const t = this.peek()
    return t.kind === "op" && t.op === op
  }
  private expect(op: string): void {
    const t = this.next()
    if (t.kind !== "op" || t.op !== op) throw new LangError(`expected '${op}'`, t.pos)
  }
  parse(): Expr {
    const e = this.expr(0)
    const t = this.peek()
    if (t.kind !== "eof") throw new LangError("trailing input", t.pos)
    return e
  }
  expr(min: number): Expr {
    let left = this.unary()
    for (;;) {
      const t = this.peek()
      if (t.kind === "op" && t.op === "?" && min === 0) {
        this.next()
        const then = this.expr(0)
        this.expect(":")
        const els = this.expr(0)
        left = { type: "if", cond: left, then, else: els }
        continue
      }
      if (t.kind !== "op" || !(t.op in PREC)) break
      const [p, right] = PREC[t.op]
      if (p < min) break
      this.next()
      const rhs = this.expr(right ? p : p + 1)
      left = { type: "bin", op: t.op, left, right: rhs }
    }
    return left
  }
  unary(): Expr {
    if (this.isOp("-")) {
      this.next()
      return { type: "neg", arg: this.unary() }
    }
    return this.postfix(this.primary())
  }
  postfix(e: Expr): Expr {
    while (this.isOp("(")) {
      this.next()
      const args: Expr[] = []
      if (!this.isOp(")")) {
        do {
          args.push(this.expr(0))
        } while (this.isOp(",") && this.next())
      }
      this.expect(")")
      e = { type: "call", callee: e, args }
    }
    return e
  }
  primary(): Expr {
    const t = this.next()
    switch (t.kind) {
      case "num":
        return { type: "num", value: t.value }
      case "id":
        if (t.name === "let") {
          const name = this.next()
          if (name.kind !== "id") throw new LangError("expected a name", name.pos)
          this.expect("=")
          const value = this.expr(0)
          const kw = this.next()
          if (kw.kind !== "id" || kw.name !== "in") throw new LangError("expected 'in'", kw.pos)
          return { type: "let", name: name.name, value, body: this.expr(0) }
        }
        return { type: "var", name: t.name }
      case "op":
        if (t.op === "(") {
          const e = this.expr(0)
          this.expect(")")
          return e
        }
        if (t.op === "\\") {
          const params: string[] = []
          while (this.peek().kind === "id") {
            const p = this.next()
            if (p.kind === "id") params.push(p.name)
          }
          this.expect("=>")
          return { type: "fn", params, body: this.expr(0) }
        }
        throw new LangError(`unexpected '${t.op}'`, t.pos)
      case "eof":
        throw new LangError("unexpected end", t.pos)
    }
  }
}

function num(v: Value): number {
  if (typeof v !== "number") throw new LangError("expected a number", -1)
  return v
}

let steps = 0

function evaluate(e: Expr, env: Env): Value {
  if (++steps > 3000) throw new LangError("too many steps", -1)
  switch (e.type) {
    case "num":
      return e.value
    case "var":
      return env.get(e.name)
    case "neg":
      return -num(evaluate(e.arg, env))
    case "bin": {
      const a = num(evaluate(e.left, env))
      const b = num(evaluate(e.right, env))
      switch (e.op) {
        case "+": return a + b
        case "-": return a - b
        case "*": return a * b
        case "/":
          if (b === 0) throw new LangError("division by zero", -1)
          return a / b
        case "%": return a % b
        case "^": return a ** b
        case "==": return a === b ? 1 : 0
        case "!=": return a !== b ? 1 : 0
        case "<": return a < b ? 1 : 0
        case ">": return a > b ? 1 : 0
        case "<=": return a <= b ? 1 : 0
        case ">=": return a >= b ? 1 : 0
      }
      throw new LangError(`unknown operator ${e.op}`, -1)
    }
    case "if":
      return num(evaluate(e.cond, env)) !== 0 ? evaluate(e.then, env) : evaluate(e.else, env)
    case "fn":
      return { tag: "closure", params: e.params, body: e.body, env }
    case "let": {
      const inner = new Env(env)
      inner.set(e.name, evaluate(e.value, inner))
      return evaluate(e.body, inner)
    }
    case "call": {
      const f = evaluate(e.callee, env)
      const args = e.args.map((a) => evaluate(a, env))
      if (typeof f === "number") throw new LangError("cannot call a number", -1)
      if (f.tag === "builtin") return f.fn(args.map(num))
      if (args.length !== f.params.length) throw new LangError(`expected ${f.params.length} arguments, got ${args.length}`, -1)
      const scope = new Env(f.env)
      f.params.forEach((p, i) => scope.set(p, args[i]))
      return evaluate(f.body, scope)
    }
  }
}

function show(v: Value): string {
  if (typeof v === "number") return Number.isInteger(v) ? String(v) : v.toFixed(4)
  return v.tag === "closure" ? `<fn(${v.params.join(", ")})>` : `<builtin ${v.name}>`
}

function print(e: Expr): string {
  switch (e.type) {
    case "num": return String(e.value)
    case "var": return e.name
    case "neg": return `(-${print(e.arg)})`
    case "bin": return `(${print(e.left)} ${e.op} ${print(e.right)})`
    case "call": return `${print(e.callee)}(${e.args.map(print).join(", ")})`
    case "fn": return `\\${e.params.join(" ")} => ${print(e.body)}`
    case "let": return `let ${e.name} = ${print(e.value)} in ${print(e.body)}`
    case "if": return `(${print(e.cond)} ? ${print(e.then)} : ${print(e.else)})`
  }
}

export function main(): void {
  const global = new Env()
  const builtins: [string, (a: number[]) => number][] = [
    ["sqrt", (a) => Math.sqrt(a[0])],
    ["max", (a) => Math.max(...a)],
    ["sum", (a) => a.reduce((x, y) => x + y, 0)],
  ]
  for (const [name, fn] of builtins) global.set(name, { tag: "builtin", name, fn })
  global.set("pi", Math.PI)
  const programs = [
    "1 + 2 * 3",
    "2 ^ 3 ^ 2",
    "-(4 - 10) % 4",
    "sqrt(2) * sqrt(2)",
    "let sq = \\x => x * x in sq(12) + sq(5)",
    "let fact = \\n => n <= 1 ? 1 : n * fact(n - 1) in fact(10)",
    "let fib = \\n => n < 2 ? n : fib(n - 1) + fib(n - 2) in fib(15)",
    "let compose = \\f g => \\x => f(g(x)) in compose(\\x => x + 1, \\x => x * 2)(5)",
    "max(3, 9, sum(1, 2, 3), pi)",
    "\\a b => a",
    "1 / 0",
    "foo + 1",
    "3 $ 4",
    "(1 + 2",
    "let f = \\x => x in f(1, 2)",
    "let loop = \\n => loop(n + 1) in loop(0)",
    "5(3)",
  ]
  for (const src of programs) {
    steps = 0
    try {
      const ast = new Parser(tokenize(src)).parse()
      console.log(`${src.padEnd(72)} => ${show(evaluate(ast, global))}  [${print(ast).length}]`)
    } catch (err) {
      if (err instanceof LangError) {
        const where = err.pos >= 0 ? ` at ${err.pos}` : ""
        console.log(`${src.padEnd(72)} !! ${err.name}: ${err.message}${where}`)
      } else {
        console.log("internal", err)
      }
    }
  }
  console.log(print(new Parser(tokenize("let f = \\x y => x ^ -y in f(2, 3) >= 0.1 ? 1 : 0")).parse()))
}
