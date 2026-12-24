import { z } from "zod";

interface ClaimInput {
  readonly leaseDurationMs: number;
  readonly limit: number;
  readonly lockedBy: string;
  readonly now: Date;
}

const claimSchema = z.object({
  leaseDurationMs: z.number().int().positive(),
  limit: z.number().int().positive().max(100),
  lockedBy: z.string().trim().min(1),
  now: z.date(),
});

function check(input: ClaimInput): string {
  const r = claimSchema.safeParse(input);
  return r.success ? `ok ${r.data.now.toISOString()} ${r.data.limit}` : r.error.issues.map((i) => `${i.path.join(".")}:${i.code}`).join(",");
}

function checkUnknown(input: unknown): string {
  const r = claimSchema.safeParse(input);
  return r.success ? `ok ${r.data.lockedBy}` : r.error.issues.map((i) => `${i.path.join(".")}:${i.code}`).join(",");
}

export function main(): void {
  const now = new Date("2026-01-02T03:04:05.000Z");
  console.log(check({ leaseDurationMs: 60000, limit: 20, lockedBy: "worker-1", now }));
  console.log(checkUnknown({ leaseDurationMs: 60000, limit: 20, lockedBy: " w ", now }));
  console.log(z.date().safeParse(now).success, z.date().safeParse("2026-01-02").success);
}
