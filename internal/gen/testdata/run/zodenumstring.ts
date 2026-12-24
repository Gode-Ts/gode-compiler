// A value of the program's own union of literals passes where a z.enum's
// is read: as a default, and as a property of the type a schema infers.
import { z } from "zod"

type Sort = "name-asc" | "name-desc"

export const defaults = {
  page: 1,
  sort: "name-desc" as Sort,
}

const query = z.object({
  page: z.number().int().positive().default(defaults.page),
  sort: z.enum(["name-asc", "name-desc"]).default(defaults.sort),
})

type Query = z.infer<typeof query>

function withSort(q: Query, sort: Sort): Query {
  return { ...q, sort }
}

export function main(): void {
  const q = query.parse({})
  const r = withSort(q, "name-asc")
  console.log(q.page, q.sort, r.sort, query.safeParse({ sort: "otro" }).success)
}
