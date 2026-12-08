// A small Markdown renderer: block parsing, inline rules with regex
// callbacks, a table of contents with slugs, and word statistics.

interface Heading {
  level: number
  text: string
  slug: string
}

type Block =
  | { kind: "heading"; level: number; text: string }
  | { kind: "para"; text: string }
  | { kind: "list"; ordered: boolean; items: string[] }
  | { kind: "code"; lang: string; body: string }
  | { kind: "quote"; text: string }
  | { kind: "rule" }

const ENTITIES: Record<string, string> = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }
const escapeHtml = (s: string): string => s.replace(/[&<>"']/g, (c) => ENTITIES[c] ?? c)

function slugify(text: string, seen: Map<string, number>): string {
  const base = text
    .toLowerCase()
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .replace(/[^a-z0-9\s-]/g, "")
    .trim()
    .replace(/\s+/g, "-")
  const n = seen.get(base) ?? 0
  seen.set(base, n + 1)
  return n === 0 ? base : `${base}-${n}`
}

function parseBlocks(src: string): Block[] {
  const lines = src.replace(/\r\n?/g, "\n").split("\n")
  const out: Block[] = []
  let i = 0
  while (i < lines.length) {
    const line = lines[i]
    if (line.trim() === "") {
      i++
      continue
    }
    const fence = /^```(\w*)\s*$/.exec(line)
    if (fence) {
      const body: string[] = []
      i++
      while (i < lines.length && !lines[i].startsWith("```")) body.push(lines[i++])
      i++
      out.push({ kind: "code", lang: fence[1] || "text", body: body.join("\n") })
      continue
    }
    const h = /^(#{1,6})\s+(.*?)\s*#*$/.exec(line)
    if (h) {
      out.push({ kind: "heading", level: h[1].length, text: h[2] })
      i++
      continue
    }
    if (/^(\*\s*){3,}$|^(-\s*){3,}$/.test(line)) {
      out.push({ kind: "rule" })
      i++
      continue
    }
    const item = /^\s*([-*+]|\d+[.)])\s+(.*)$/
    if (item.test(line)) {
      const ordered = /^\s*\d/.test(line)
      const items: string[] = []
      while (i < lines.length && item.test(lines[i])) items.push(item.exec(lines[i++])![2])
      out.push({ kind: "list", ordered, items })
      continue
    }
    if (line.startsWith(">")) {
      const q: string[] = []
      while (i < lines.length && lines[i].startsWith(">")) q.push(lines[i++].replace(/^>\s?/, ""))
      out.push({ kind: "quote", text: q.join(" ") })
      continue
    }
    const para: string[] = []
    while (i < lines.length && lines[i].trim() !== "" && !/^(#|```|>|\s*[-*+]\s)/.test(lines[i])) para.push(lines[i++].trim())
    out.push({ kind: "para", text: para.join(" ") })
  }
  return out
}

function inline(text: string): string {
  const codes: string[] = []
  let s = text.replace(/`([^`]+)`/g, (_, code: string) => {
    codes.push(`<code>${escapeHtml(code)}</code>`)
    return `\u0000${codes.length - 1}\u0000`
  })
  s = escapeHtml(s)
  s = s
    .replace(/\*\*(.+?)\*\*/g, "<strong>$1</strong>")
    .replace(/(?<![*\w])\*(?!\s)(.+?)(?<!\s)\*(?![*\w])/g, "<em>$1</em>")
    .replace(/\[([^\]]+)\]\(([^)\s]+)(?:\s+&quot;(.*?)&quot;)?\)/g, (_, label: string, href: string, title?: string) =>
      `<a href="${href}"${title ? ` title="${title}"` : ""}>${label}</a>`,
    )
    .replace(/~~(.+?)~~/g, "<del>$1</del>")
  return s.replace(/\u0000(\d+)\u0000/g, (_, n: string) => codes[Number(n)])
}

function render(blocks: Block[]): { html: string; toc: Heading[] } {
  const seen = new Map<string, number>()
  const toc: Heading[] = []
  const html = blocks.map((b): string => {
    switch (b.kind) {
      case "heading": {
        const slug = slugify(b.text, seen)
        toc.push({ level: b.level, text: b.text, slug })
        return `<h${b.level} id="${slug}">${inline(b.text)}</h${b.level}>`
      }
      case "para":
        return `<p>${inline(b.text)}</p>`
      case "list": {
        const tag = b.ordered ? "ol" : "ul"
        return `<${tag}>${b.items.map((it) => `<li>${inline(it)}</li>`).join("")}</${tag}>`
      }
      case "code":
        return `<pre><code class="lang-${b.lang}">${escapeHtml(b.body)}</code></pre>`
      case "quote":
        return `<blockquote>${inline(b.text)}</blockquote>`
      case "rule":
        return "<hr>"
    }
  })
  return { html: html.join("\n"), toc }
}

function stats(src: string): string {
  const words = src.toLowerCase().match(/\p{L}+(?:'\p{L}+)?/gu) ?? []
  const freq = new Map<string, number>()
  for (const w of words) if (w.length > 3) freq.set(w, (freq.get(w) ?? 0) + 1)
  const top = [...freq].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])).slice(0, 5)
  const longest = words.reduce((a, w) => (w.length > a.length ? w : a), "")
  return `${words.length} words, ${freq.size} distinct (>3), longest "${longest}", top: ${top.map(([w, n]) => `${w}×${n}`).join(", ")}`
}

export function main(): void {
  const doc = [
    "# Café & Crème Guide",
    "",
    "Welcome to the **definitive** guide to *coffee*. See [the source](https://example.com \"Example\") or `npm i café`.",
    "",
    "## Brewing  ##",
    "",
    "1. Grind the beans",
    "2. Heat water to <96°C>",
    "3. Pour *slowly* — don't rush",
    "",
    "> Coffee is a language in itself.",
    "> — Jackie Chan",
    "",
    "```ts",
    "const cup = brew({ size: 'large' }) && \"hot\"",
    "```",
    "",
    "---",
    "",
    "## Brewing",
    "- ~~instant~~ never",
    "* espresso",
    "+ pour-over with a `V60`",
    "",
    "### Crème brûlée pairing",
    "It's sweet, it's rich; it's the café's crème de la crème.",
  ].join("\r\n")
  const blocks = parseBlocks(doc)
  console.log(blocks.map((b) => b.kind).join(" "))
  const { html, toc } = render(blocks)
  console.log(html)
  for (const h of toc) console.log(`${"  ".repeat(h.level - 1)}- [${h.text}](#${h.slug})`)
  console.log(stats(doc))
}
