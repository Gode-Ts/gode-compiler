// The part of Zentra's @zentra-os/zod-primitives that the test reads, as
// Zentra writes it.
import { z } from "@zentra-os/result"

export const requiredText = z.string().trim().min(1)
export const optionalText = z.string().trim().optional()
export const nullableText = z.string().trim().nullable()
export const id = z.string().uuid()
export const email = z.string().trim().toLowerCase().email()
export const positiveInt = z.coerce.number().int().positive()
export const nonNegativeInt = z.coerce.number().int().nonnegative()
export const page = z.coerce.number().int().positive().default(1)
export const pageSize = z.union([z.literal(5), z.literal(10), z.literal(20), z.literal(30)]).default(10)

export function sortField<T extends readonly [string, ...string[]]>(allowed: T) {
  return z.enum(allowed).optional()
}

export const zp = {
  requiredText,
  optionalText,
  nullableText,
  id,
  email,
  positiveInt,
  nonNegativeInt,
  page,
  pageSize,
  sortField,
} as const
