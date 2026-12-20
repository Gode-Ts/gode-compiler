// A call of an async function passed to a Promise<T> parameter, awaited
// where it is made; callbacks of T | Promise<T>; Extract and Exclude of
// unions of objects.
type PageContext = { ok: true; tenant: string } | { ok: false; content: string }

const log: string[] = []

async function resolvePageContext(input: { tenant: string | null }): Promise<PageContext> {
  log.push("resolve " + (input.tenant ?? "-"))
  if (input.tenant === null) return { ok: false, content: "login" }
  return { ok: true, tenant: input.tenant }
}

async function renderPage<TContext extends { ok: boolean }, T>(
  contextPromise: Promise<TContext>,
  renderOk: (context: Extract<TContext, { ok: true }>) => T | Promise<T>,
): Promise<T | string> {
  log.push("render")
  const context = await contextPromise
  if (!context.ok) {
    return (context as Extract<TContext, { ok: false; content: string }>).content
  }
  return renderOk(context as Extract<TContext, { ok: true }>)
}

async function page(tenant: string | null): Promise<string> {
  const out = await renderPage(resolvePageContext({ tenant }), async (context) => {
    return "page of " + context.tenant
  })
  return String(out)
}

export async function main(): Promise<void> {
  console.log(await page("t1"))
  console.log(await page(null))
  console.log(log.join(", "))
  console.log(await more())
}

type Shape = { kind: "circle"; r: number } | { kind: "square"; side: number } | { kind: "dot" }
type Round = Extract<Shape, { kind: "circle" }>
type Flat = Exclude<Shape, { kind: "circle" }>

function area(s: Round): number {
  return Math.round(Math.PI * s.r * s.r)
}

function flatName(s: Flat): string {
  return s.kind === "square" ? "square " + s.side : "dot"
}

export async function more(): Promise<string> {
  // A callback that returns at once, of T | Promise<T>.
  const out = await renderPage(resolvePageContext({ tenant: "t2" }), (context) => "sync " + context.tenant)
  return [String(out), String(area({ kind: "circle", r: 2 })), flatName({ kind: "square", side: 3 }), flatName({ kind: "dot" })].join(" | ")
}
