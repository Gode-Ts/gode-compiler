// z.discriminatedUnion of zod 4 and zod/v3: the option its key names
// reads the value; a key no option has is an issue at the key. And a
// union of a literal and an array of strings.
import { z } from "zod"
import { z as z3 } from "zod/v3"

const Runtime = z.discriminatedUnion("mode", [
  z.object({ mode: z.literal("local"), resolver: z.string().min(1) }).strict(),
  z.object({ mode: z.literal("remote"), resolver: z.string().min(1), transport: z.enum(["http", "grpc"]) }).strict(),
])

const Runtime3 = z3.discriminatedUnion("mode", [
  z3.object({ mode: z3.literal("local"), resolver: z3.string().min(1) }).strict(),
  z3.object({ mode: z3.literal("remote"), resolver: z3.string().min(1), transport: z3.enum(["http", "grpc"]) }).strict(),
])

const Target = z.union([z.literal("*"), z.array(z.string()).min(1)]).optional()
const Target3 = z3.union([z3.literal("*"), z3.array(z3.string()).min(1)]).optional()

function issues(s: z.ZodType, v: unknown): string {
  const r = s.safeParse(v)
  if (r.success) return "ok " + JSON.stringify(r.data)
  return r.error.issues.map((i) => i.code + "@" + i.path.join(".") + ": " + i.message).join(" | ")
}

function issues3(s: z3.ZodType, v: unknown): string {
  const r = s.safeParse(v)
  if (r.success) return "ok " + JSON.stringify(r.data)
  return r.error.issues.map((i) => i.code + "@" + i.path.join(".") + ": " + i.message).join(" | ")
}

export function main(): void {
  const inputs: unknown[] = [
    { mode: "local", resolver: "r" },
    { mode: "remote", resolver: "r", transport: "grpc" },
    { mode: "remote", resolver: "" },
    { mode: "cloud", resolver: "r" },
    { resolver: "r" },
    "local",
    { mode: "local", resolver: "r", extra: 1 },
  ]
  for (const v of inputs) {
    console.log(issues(Runtime, v))
    console.log(issues3(Runtime3, v))
  }
  const none: string[] = []
  const targets: unknown[] = ["*", ["a", "b"], none, "x", undefined, [1]]
  for (const v of targets) {
    console.log(issues(Target, v))
    console.log(issues3(Target3, v))
  }
  const r = Runtime.parse({ mode: "remote", resolver: "x", transport: "http" })
  if (r.mode === "remote") {
    console.log(r.transport, r.resolver)
  }
  const t = Target.parse(["a"])
  console.log(Array.isArray(t) ? t.join(",") : t ?? "none")
}
