// x.version === 2 narrows a union where the version is a number literal
// type, optional in some members, also through a Result's value and of
// z.literal(2). numlitnarrow.out is Node's.
import { err, ok, type Result } from "neverthrow"
import { z } from "zod"

type PassengerV2 = { aud: "movitaxi-passenger"; contractVersion: 2; distributionId: string; tenantId: string; passengerId: string }
type PassengerV1 = { sub: string; tenantId: string; passengerId: string; contractVersion?: 1 }
type DriverV2 = { aud: "movitaxi-driver"; contractVersion: 2; distributionId: string; tenantId: string; driverId: string }
type DriverV1 = { sub: string; driverId: string; contractVersion?: 1 }

function verifyPassenger(token: string): Result<PassengerV2 | PassengerV1, Error> {
  if (token === "p2") return ok({ aud: "movitaxi-passenger", contractVersion: 2, distributionId: "movitaxi-cliente", tenantId: "t1", passengerId: "p" })
  if (token === "p1") return ok({ sub: "s", tenantId: "t1", passengerId: "p" })
  return err(new Error("bad passenger token"))
}

function verifyDriver(token: string): Result<DriverV2 | DriverV1, Error> {
  if (token === "d2") return ok({ aud: "movitaxi-driver", contractVersion: 2, distributionId: "movitaxi-conductor", tenantId: "t2", driverId: "d" })
  if (token === "d1") return ok({ sub: "s", driverId: "d" })
  return err(new Error("bad driver token"))
}

function check(audience: "passenger" | "driver", token: string): string {
  const claims = audience === "passenger" ? verifyPassenger(token) : verifyDriver(token)
  if (claims.isErr() || claims.value.contractVersion !== 2) {
    return "401"
  }
  return claims.value.distributionId + "@" + claims.value.tenantId
}

function mainTypes(): void {
  console.log(check("passenger", "p2"), check("passenger", "p1"), check("driver", "d2"), check("driver", "d1"), check("driver", "x"))
}

const v2Schema = z.object({ contractVersion: z.literal(2), distributionId: z.string(), tenantId: z.string() })
const v1Schema = z.object({ sub: z.string() })
type Claims = z.infer<typeof v2Schema> | (z.infer<typeof v1Schema> & { readonly contractVersion?: 1 })

function parse(input: unknown): Claims | null {
  const v2 = v2Schema.safeParse(input)
  if (v2.success) return v2.data
  const v1 = v1Schema.safeParse(input)
  return v1.success ? v1.data : null
}

function describe(input: unknown): string {
  const claims = parse(input)
  if (claims === null) return "invalid"
  if (claims.contractVersion === 2) {
    return "v2 " + claims.distributionId + "@" + claims.tenantId
  }
  return "older"
}

export function main(): void {
  mainTypes()
  console.log(describe({ contractVersion: 2, distributionId: "apex-cliente", tenantId: "t9" }), describe({ sub: "s" }), describe(3))
}
