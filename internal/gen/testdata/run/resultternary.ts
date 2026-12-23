// A ternary of Results of different values is a Result of either: the
// union of the two objects, or unknown. resultternary.out is Node's.
import { err, ok, type Result } from "neverthrow"

type LiveMap = { kind: "map"; drivers: number }
type Requests = { kind: "requests"; pending: string[] }

function parseMap(input: unknown): Result<LiveMap, Error> {
  return typeof input === "number" ? ok({ kind: "map", drivers: input }) : err(new Error("bad map"))
}

function parseRequests(input: unknown): Result<Requests, Error> {
  return Array.isArray(input) ? ok({ kind: "requests", pending: input.map(String) }) : err(new Error("bad requests"))
}

function validate(type: "live-map" | "ride-requests", input: unknown): string {
  const validated = type === "live-map" ? parseMap(input) : parseRequests(input)
  if (validated.isErr()) {
    return "error: " + validated.error.message
  }
  let payload: unknown = input
  payload = validated.value
  return JSON.stringify(payload)
}

export function main(): void {
  console.log(validate("live-map", 3), validate("live-map", "x"), validate("ride-requests", ["a", "b"]), validate("ride-requests", 2))
}
