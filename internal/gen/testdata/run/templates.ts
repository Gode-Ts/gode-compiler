// A template engine: regex replace with callbacks that throw, optional
// groups, getters/setters, statics, custom and native errors, normalize.

// A tiny template engine and markdown-ish renderer: regex with callbacks,
// classes with getters/setters and statics, custom errors, Object helpers.

class TemplateError extends Error {
  constructor(
    message: string,
    public readonly line: number,
  ) {
    super(message)
    this.name = "TemplateError"
  }
}

type Vars = Record<string, string | number | boolean>

class Template {
  static readonly OPEN = "{{"
  static count = 0
  private readonly source: string
  private _uses = 0

  constructor(source: string) {
    this.source = source
    Template.count++
  }

  get uses(): number {
    return this._uses
  }

  set uses(n: number) {
    if (n < 0) throw new RangeError("uses must be positive")
    this._uses = n
  }

  render(vars: Vars): string {
    this.uses++
    const lines = this.source.split("\n")
    return lines
      .map((line, i) =>
        line.replace(/\{\{\s*(\w+)(?:\s*\|\s*(\w+))?\s*\}\}/g, (_m: string, name: string, filter?: string) => {
          if (!(name in vars)) throw new TemplateError(`unknown variable "${name}"`, i + 1)
          const v = vars[name]
          const s = String(v)
          switch (filter) {
            case "upper":
              return s.toUpperCase()
            case "title":
              return s.replace(/\b\w/g, (c) => c.toUpperCase())
            case "money":
              return typeof v === "number" ? v.toFixed(2) : s
            case undefined:
              return s
            default:
              throw new TemplateError(`unknown filter "${filter}"`, i + 1)
          }
        }),
      )
      .join("\n")
  }
}

function slugify(s: string): string {
  return s
    .toLowerCase()
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
}

function wrap(text: string, width: number): string[] {
  const words = text.split(/\s+/).filter(Boolean)
  const lines: string[] = []
  let cur = ""
  for (const w of words) {
    if (cur && (cur + " " + w).length > width) {
      lines.push(cur)
      cur = w
    } else {
      cur = cur ? `${cur} ${w}` : w
    }
  }
  if (cur) lines.push(cur)
  return lines
}

export function main(): void {
  const t = new Template("Hello {{ name | title }}!\nYou owe {{amount|money}} to {{ shop | upper }}.\nVIP: {{vip}}")
  console.log(t.render({ name: "josé maría", amount: 12.5, shop: "Café Ñandú", vip: true }))
  console.log(t.uses, Template.count, Template.OPEN)
  try {
    t.render({ name: "x", amount: 1, shop: "y" })
  } catch (e) {
    if (e instanceof TemplateError) console.log(e.name, e.message, "line", e.line)
  }
  try {
    new Template("{{ a | nope }}").render({ a: 1 })
  } catch (e) {
    console.log(e instanceof TemplateError ? `${e.name}@${e.line}: ${e.message}` : "other")
  }
  try {
    t.uses = -1
  } catch (e) {
    console.log(e instanceof RangeError, (e as Error).message)
  }
  console.log(["Héllo Wörld!", "  Ça va? --- très bien  ", "TypeScript → Go"].map(slugify))
  const para = "The quick brown fox jumps over the lazy dog and keeps running far beyond the hills"
  console.log(wrap(para, 20).map((l, i) => `${String(i + 1).padStart(2)}| ${l}`).join("\n"))
  const defaults = { color: "red", size: 3, tags: ["a"] }
  const merged = Object.assign({}, defaults, { size: 5 })
  const copy = { ...merged, tags: [...merged.tags, "b"] }
  console.log(merged, copy, Object.keys(copy).length)
  const grid = Array.from({ length: 3 }, (_, r) => Array.from({ length: 4 }, (_, c) => (r * 4 + c).toString(16)))
  console.log(grid.map((row) => row.join(" ")).join("\n"))
  console.log("a,b,c,d".split(",", 2), "2026-12-08".split("-").map(Number), "x".repeat(3).split(""))
}
