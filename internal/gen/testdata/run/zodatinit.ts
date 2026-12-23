// A zod schema parsing an environment as the module loads (as an app's
// env schema parses process.env).
import { z } from "zod/v3"

const schema = z.object({
  HOME: z.string().min(1),
  GODE_PROBE_MISSING: z.string().optional(),
})

const environment: Record<string, string | undefined> = { HOME: "/home/app", OTHER: "1" }
const atLoad = schema.safeParse(environment)
const nested = z.object({ tags: z.record(z.string()) }).safeParse({ tags: { a: "x", b: "y" } as Record<string, string> })

export function main(): void {
  console.log(atLoad.success, atLoad.success ? atLoad.data.GODE_PROBE_MISSING ?? "-" : atLoad.error.issues.map((i) => i.message).join(";"))
  console.log(nested.success ? Object.keys(nested.data.tags).join(",") : nested.error.issues.map((i) => i.message).join(";"))
}
