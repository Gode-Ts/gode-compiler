// What a contract's claims parse does (Movitaxi's mobile auth): a
// Result of one member returned as a Result of the union, one of a plain
// object copied as the member of the intersection it is, a generic
// function whose constraint has an optional property its type argument
// has not (undefined there), and a property optional in one member of
// the union and required in the other.
import { z } from "zod/v3";
import { err, ok, type Result } from "neverthrow";

class PackageError extends Error {
  constructor(
    message: string,
    readonly code: string,
  ) {
    super(message);
  }
}

const nonEmpty = z.string().min(1);
const v2Schema = z.object({
  contractVersion: z.literal(2),
  sub: nonEmpty,
  passengerId: nonEmpty,
  iat: z.number().int().nonnegative(),
  exp: z.number().int().positive(),
});
const v1Schema = z.object({
  sub: nonEmpty,
  passengerId: nonEmpty,
  exp: z.number().int().positive(),
});

type ClaimsV2 = z.infer<typeof v2Schema>;
type Claims = ClaimsV2 | (z.infer<typeof v1Schema> & { readonly contractVersion?: 1 });

function invalid(): PackageError {
  return new PackageError("Invalid claims.", "auth.invalid");
}

function parseWith<T>(schema: z.ZodType<T>, input: unknown): Result<T, PackageError> {
  const parsed = schema.safeParse(input);
  return parsed.success ? ok(parsed.data) : err(invalid());
}

function validateTimes<T extends { readonly exp: number; readonly iat?: number }>(
  claims: T,
  now: number,
): Result<T, Error> {
  if (claims.exp <= now) return err(invalid());
  if (typeof claims.iat === "number" && claims.iat > now + 60) return err(invalid());
  return ok(claims);
}

function parseV2(input: unknown, now: number): Result<ClaimsV2, Error> {
  const parsed = parseWith(v2Schema, input);
  if (parsed.isErr()) return parsed;
  return validateTimes(parsed.value, now);
}

function parseClaims(input: unknown, now: number): Result<Claims, Error> {
  if (typeof input === "object" && input !== null && "contractVersion" in input) {
    return parseV2(input, now);
  }
  const parsed = parseWith(v1Schema, input);
  if (parsed.isErr()) return parsed;
  return validateTimes(parsed.value, now);
}

function show(r: Result<Claims, Error>): string {
  if (r.isErr()) return "err " + r.error.message;
  const c = r.value;
  return "ok " + c.sub + " v" + (c.contractVersion ?? 1) + " " + JSON.stringify(c);
}

export function main(): void {
  console.log(show(parseClaims({ sub: "u1", passengerId: "p1", exp: 200 }, 100)));
  console.log(show(parseClaims({ sub: "u1", passengerId: "p1", exp: 50 }, 100)));
  console.log(show(parseClaims({ contractVersion: 2, sub: "u2", passengerId: "p2", iat: 90, exp: 300 }, 100)));
  console.log(show(parseClaims({ contractVersion: 2, sub: "u2", passengerId: "p2", iat: 900, exp: 3000 }, 100)));
  console.log(show(parseClaims({ contractVersion: 2, sub: "", passengerId: "p2", iat: 90, exp: 300 }, 100)));
  console.log(show(parseClaims({ sub: "u3" }, 100)));
}
