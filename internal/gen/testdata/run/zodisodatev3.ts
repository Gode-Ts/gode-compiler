// z.string().date(): an ISO date, YYYY-MM-DD, of a real day.
import { z } from "zod/v3"

const day = z.string().date()
const line = z
  .object({ serviceStart: day, serviceEnd: day, label: z.string() })
  .refine((x) => x.serviceStart < x.serviceEnd, "Período de la línea inválido")

export function main(): void {
  for (const v of ["2026-02-28", "2028-02-29", "2026-02-29", "2026-13-01", "26-01-01", "2026-01-01T00:00:00Z"]) {
    const r = day.safeParse(v)
    console.log(v, r.success, r.success ? r.data : r.error.issues.map((i) => `${i.code}:${i.message}`).join("|"))
  }
  const ok = line.safeParse({ serviceStart: "2026-01-01", serviceEnd: "2026-01-31", label: "a" })
  console.log(ok.success)
  const bad = line.safeParse({ serviceStart: "2026-02-01", serviceEnd: "2026-01-31", label: "a" })
  console.log(bad.success, bad.success ? "" : bad.error.issues.map((i) => i.message).join("|"))
  const dt = z.string().datetime().safeParse("nope")
  console.log(dt.success ? "" : dt.error.issues.map((i) => `${i.code}:${i.message}`).join("|"))
}
