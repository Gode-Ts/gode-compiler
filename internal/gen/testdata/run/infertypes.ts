// Conditional types with infer, of types the program declares: the value
// of a ResultAsync, what a promise resolves to, an array's element, and
// a test without infer.
import { okAsync, type ResultAsync } from "neverthrow"

interface OfferVersion {
  slug: string
  priceCents: number
  presentation: { badge?: string; title: string } | null
}

interface OfferApi {
  listVersions(): ResultAsync<OfferVersion[], Error>
  load(): Promise<{ count: number }>
}

type OkValueOf<T> = T extends ResultAsync<infer TValue, unknown> ? TValue : never
type Resolved<T> = T extends Promise<infer U> ? U : T
type ElementOf<T> = T extends (infer E)[] ? E : never
type IsText<T> = T extends string ? "text" : "other"

type CoreOfferVersion = OkValueOf<ReturnType<OfferApi["listVersions"]>>[number]
type Presentation = NonNullable<CoreOfferVersion["presentation"]>
type Loaded = Resolved<Promise<{ count: number }>>

function describe(version: CoreOfferVersion): string {
  return version.slug + ":" + version.priceCents
}

function toPresentation(p: Presentation) {
  return { ...(p.badge === undefined ? {} : { badge: p.badge }), title: p.title }
}

const api: OfferApi = {
  listVersions: () =>
    okAsync([
      { slug: "basic", priceCents: 100, presentation: { title: "Básico" } },
      { slug: "pro", priceCents: 900, presentation: { badge: "top", title: "Pro" } },
    ]),
  load: async () => ({ count: 2 }),
}

export async function main(): Promise<void> {
  const versions = await api.listVersions()
  if (versions.isErr()) return
  const first: ElementOf<OfferVersion[]> = versions.value[0]
  console.log(versions.value.map(describe).join(" "), first.slug)
  for (const v of versions.value) {
    if (v.presentation !== null) console.log(JSON.stringify(toPresentation(v.presentation)))
  }
  const loaded: Loaded = await api.load()
  const kind: IsText<string> = "text"
  const other: IsText<number> = "other"
  console.log(loaded.count, kind, other)
}
