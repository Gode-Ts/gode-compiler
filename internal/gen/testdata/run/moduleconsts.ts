// Consts of the module are narrowed as locals are: by a property that
// tells the members of a union apart, by typeof, and in a switch.

type Result =
  | { ok: true; data: { title: string; count: number } }
  | { ok: false; error: { code: string } }

const loaded: Result = { ok: true, data: { title: "uno", count: 2 } }
const missing: Result = { ok: false, error: { code: "not_found" } }
const limit: string | number = 120
const raw: unknown = "texto"

function show(): string {
  if (loaded.ok) {
    return loaded.data.title + " x" + loaded.data.count
  }
  return "fail " + loaded.error.code
}

function code(): string {
  if (!missing.ok) return missing.error.code.toUpperCase()
  return missing.data.title
}

function limitText(): string {
  if (typeof limit === "number") return "max " + (limit + 1)
  return "max " + limit.length
}

function rawText(): string {
  if (typeof raw === "string") return raw.toUpperCase()
  return "other"
}

function both(): string {
  const parts: string[] = []
  for (const r of [loaded, missing]) {
    if (r.ok) parts.push(r.data.title)
    else parts.push(r.error.code)
  }
  return parts.join(",")
}

export function main(): void {
  console.log(show(), code(), limitText(), rawText(), both())
  switch (missing.ok) {
    case false:
      console.log("missing", missing.error.code)
      break
    default:
      console.log("found")
  }
  console.log(JSON.stringify(loaded), JSON.stringify(missing))
}
