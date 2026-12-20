// A zod union of objects with a literal key, parsed and narrowed by it.
import { z } from "zod"

const Runtime = z.union([
  z.object({ mode: z.literal("local"), resolver: z.string().min(1) }).strict(),
  z.object({ mode: z.literal("remote"), resolver: z.string().min(1), transport: z.enum(["http", "grpc"]) }).strict(),
])

export function main(): void {
  const r = Runtime.parse({ mode: "remote", resolver: "x", transport: "http" })
  if (r.mode === "remote") {
    console.log(r.transport, r.resolver)
  }
}
