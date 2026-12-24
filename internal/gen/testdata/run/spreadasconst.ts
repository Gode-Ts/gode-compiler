import { ok, type Result } from "neverthrow";

type Mutation =
  | { readonly kind: "availability-state"; readonly active: boolean; readonly driverId: string; readonly vehicleId: string | null }
  | { readonly kind: "driver-lifecycle"; readonly approvalStatus: string; readonly displayName: string; readonly driverId: string; readonly tombstonedAt: Date | null }
  | { readonly kind: "driver-upsert"; readonly approvalStatus: string; readonly displayName: string; readonly driverId: string };

function parse(type: string): Result<{ approvalStatus: string; displayName: string; driverId: string }, Error> {
  return ok({ approvalStatus: "approved", displayName: `D ${type}`, driverId: "d1" });
}

function mutationFor(type: string, occurredAt: string): Result<Mutation, Error> {
  switch (type) {
    case "driver.deleted":
      return parse(type).map((value) => ({
        ...value,
        kind: "driver-lifecycle" as const,
        tombstonedAt: new Date(occurredAt),
      }));
    case "driver.restored":
      return parse(type).map((value) => ({
        ...value,
        kind: "driver-lifecycle" as const,
        tombstonedAt: null,
      }));
    default:
      return parse(type).map((value) => ({ ...value, kind: "driver-upsert" as const }));
  }
}

export function main(): void {
  for (const t of ["driver.deleted", "driver.restored", "driver.created"]) {
    const m = mutationFor(t, "2026-01-02T03:04:05.000Z");
    if (m.isOk()) {
      const v = m.value;
      console.log(v.kind, v.driverId, v.kind === "driver-lifecycle" ? String(v.tombstonedAt?.toISOString() ?? null) : "-");
    }
  }
}
