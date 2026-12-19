// The part of Zentra's @zentra-os/result that gode's
// @zentra-os/decorators reads, as Zentra writes it.
import { err, ok, type Result } from "neverthrow"
import type { ZodError, ZodType } from "zod/v3"

export type { Result } from "neverthrow"
export { err, errAsync, ok, okAsync, ResultAsync } from "neverthrow"
export type { RefinementCtx, ZodError, ZodType, ZodTypeAny } from "zod/v3"
export { z } from "zod/v3"

export class ZentraZodValidationError extends Error {
  readonly issues: readonly string[]

  constructor(issues: readonly string[]) {
    super(`Invalid input:\n- ${issues.join("\n- ")}`)
    this.issues = issues
    this.name = "ZentraZodValidationError"
  }
}

export function formatZodErrorIssues(error: ZodError): string[] {
  return error.issues.map((issue) => {
    const path = issue.path && issue.path.length > 0 ? `${issue.path.join(".")}: ` : ""
    return `${path}${issue.message}`
  })
}

export class ZentraResult {
  static parseWithZod<T>(schema: ZodType<T>, input: unknown, mapError: (error: ZodError) => Error): Result<T, Error> {
    const parsed = schema.safeParse(input)
    if (parsed.success) {
      return ok(parsed.data)
    }
    return err(mapError(parsed.error))
  }
}
