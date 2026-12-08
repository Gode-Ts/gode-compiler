// A calculator: tokenizer, recursive-descent parser with private methods,
// a recursive union AST, evaluator, errors with positions.

// A calculator: tokenizer, recursive-descent parser to a discriminated
// union AST, evaluator with variables, pretty printer, error positions.

type Token =
  | { kind: "num"; value: number; pos: number }
  | { kind: "ident"; name: string; pos: number }
  | { kind: "op"; op: string; pos: number }
  | { kind: "eof"; pos: number }

type Node =
  | { type: "num"; value: number }
  | { type: "var"; name: string }
  | { type: "bin"; op: string; left: Node; right: Node }
  | { type: "neg"; arg: Node }
  | { type: "call"; fn: string; args: Node[] }

class ParseError extends Error {
  constructor(message: string, public readonly pos: number) {
    super(message)
    this.name = "ParseError"
  }
}

function tokenize(src: string): Token[] {
  const out: Token[] = []
  let i = 0
  while (i < src.length) {
    const c = src[i]
    if (c === " ") {
      i++
      continue
    }
    if (/[0-9.]/.test(c)) {
      const start = i
      while (i < src.length && /[0-9.]/.test(src[i])) i++
      out.push({ kind: "num", value: parseFloat(src.slice(start, i)), pos: start })
    } else if (/[a-z_]/i.test(c)) {
      const start = i
      while (i < src.length && /\w/.test(src[i])) i++
      out.push({ kind: "ident", name: src.slice(start, i), pos: start })
    } else if ("+-*/^(),".includes(c)) {
      out.push({ kind: "op", op: c, pos: i })
      i++
    } else {
      throw new ParseError(`unexpected '${c}'`, i)
    }
  }
  out.push({ kind: "eof", pos: src.length })
  return out
}

class Parser {
  #toks: Token[]
  #i = 0
  constructor(toks: Token[]) {
    this.#toks = toks
  }
  get #peek(): Token {
    return this.#toks[this.#i]
  }
  #isOp(op: string): boolean {
    const t = this.#peek
    return t.kind === "op" && t.op === op
  }
  #expect(op: string): void {
    if (!this.#isOp(op)) throw new ParseError(`expected '${op}'`, this.#peek.pos)
    this.#i++
  }
  parse(): Node {
    const n = this.#sum()
    if (this.#peek.kind !== "eof") throw new ParseError("trailing input", this.#peek.pos)
    return n
  }
  #sum(): Node {
    let left = this.#product()
    while (this.#isOp("+") || this.#isOp("-")) {
      const t = this.#toks[this.#i++]
      const op = t.kind === "op" ? t.op : "?"
      left = { type: "bin", op, left, right: this.#product() }
    }
    return left
  }
  #product(): Node {
    let left = this.#power()
    while (this.#isOp("*") || this.#isOp("/")) {
      const t = this.#toks[this.#i++]
      const op = t.kind === "op" ? t.op : "?"
      left = { type: "bin", op, left, right: this.#power() }
    }
    return left
  }
  #power(): Node {
    const base = this.#unary()
    if (this.#isOp("^")) {
      this.#i++
      return { type: "bin", op: "^", left: base, right: this.#power() }
    }
    return base
  }
  #unary(): Node {
    if (this.#isOp("-")) {
      this.#i++
      return { type: "neg", arg: this.#unary() }
    }
    return this.#atom()
  }
  #atom(): Node {
    const t = this.#peek
    switch (t.kind) {
      case "num":
        this.#i++
        return { type: "num", value: t.value }
      case "ident": {
        this.#i++
        if (!this.#isOp("(")) return { type: "var", name: t.name }
        this.#i++
        const args: Node[] = []
        if (!this.#isOp(")")) {
          do {
            if (args.length) this.#i++
            args.push(this.#sum())
          } while (this.#isOp(","))
        }
        this.#expect(")")
        return { type: "call", fn: t.name, args }
      }
      case "op":
        if (t.op === "(") {
          this.#i++
          const n = this.#sum()
          this.#expect(")")
          return n
        }
        throw new ParseError(`unexpected '${t.op}'`, t.pos)
      case "eof":
        throw new ParseError("unexpected end", t.pos)
    }
  }
}

const fns: Record<string, (...xs: number[]) => number> = {
  max: (...xs) => Math.max(...xs),
  min: (...xs) => Math.min(...xs),
  sqrt: (x) => Math.sqrt(x),
  abs: (x) => Math.abs(x),
}

function evaluate(n: Node, env: Map<string, number>): number {
  switch (n.type) {
    case "num":
      return n.value
    case "var": {
      const v = env.get(n.name)
      if (v === undefined) throw new Error(`unknown variable ${n.name}`)
      return v
    }
    case "neg":
      return -evaluate(n.arg, env)
    case "call": {
      const f = fns[n.fn]
      if (!f) throw new Error(`unknown function ${n.fn}`)
      return f(...n.args.map((a) => evaluate(a, env)))
    }
    case "bin": {
      const a = evaluate(n.left, env)
      const b = evaluate(n.right, env)
      switch (n.op) {
        case "+": return a + b
        case "-": return a - b
        case "*": return a * b
        case "/": return a / b
        case "^": return a ** b
        default: throw new Error(`bad op ${n.op}`)
      }
    }
  }
}

function show(n: Node): string {
  switch (n.type) {
    case "num": return String(n.value)
    case "var": return n.name
    case "neg": return `-${show(n.arg)}`
    case "call": return `${n.fn}(${n.args.map(show).join(", ")})`
    case "bin": return `(${show(n.left)} ${n.op} ${show(n.right)})`
  }
}

function depth(n: Node): number {
  switch (n.type) {
    case "bin": return 1 + Math.max(depth(n.left), depth(n.right))
    case "neg": return 1 + depth(n.arg)
    case "call": return 1 + n.args.reduce((m, a) => Math.max(m, depth(a)), 0)
    default: return 0
  }
}

export function main(): void {
  const env = new Map<string, number>([["x", 3], ["y", 4], ["pi", Math.PI]])
  const inputs = [
    "1 + 2 * 3",
    "2 ^ 3 ^ 2",
    "-(x + y) * 2",
    "sqrt(x*x + y*y)",
    "max(1, x, y, 2) / min(8, 2)",
    "pi * 2",
    "1 / 0",
    "1 + ",
    "3 $ 4",
    "foo(1)",
    "z + 1",
    "(1 + 2",
    "2 3",
  ]
  for (const src of inputs) {
    try {
      const ast = new Parser(tokenize(src)).parse()
      const v = evaluate(ast, env)
      console.log(src.padEnd(30), "=>", show(ast).padEnd(34), "=", Number.isInteger(v) ? v : v.toFixed(4), `depth ${depth(ast)}`)
    } catch (e) {
      if (e instanceof ParseError) {
        console.log(src.padEnd(30), "!!", `${e.name} at ${e.pos}: ${e.message}`)
        console.log(" ".repeat(e.pos) + "^")
      } else if (e instanceof Error) {
        console.log(src.padEnd(30), "!!", e.message)
      }
    }
  }
  const it = tokenize("a+1")[Symbol.iterator]()
  let r = it.next()
  const kinds: string[] = []
  while (!r.done) {
    kinds.push(r.value.kind)
    r = it.next()
  }
  console.log(kinds, Array.from({ length: 4 }, (_, i) => i * i))
}
