import { z } from "zod/v3"

interface PersistenceOptions {
  readonly databaseUrlEnvVar: string
  readonly envSchema: z.ZodObject<z.ZodRawShape>
}

function readEnv(config: PersistenceOptions, input: Record<string, unknown>): Record<string, unknown> | string {
  const fullSchema = z.object({
    [config.databaseUrlEnvVar]: z.string().min(1),
    ...config.envSchema.shape,
  })
  const parsed = fullSchema.safeParse(input)
  if (!parsed.success) {
    return parsed.error.issues.map((i) => `${i.path.join(".")}: ${i.message}`).join("; ")
  }
  return parsed.data
}

function parseWith<TOutput>(schema: z.ZodType<TOutput>, input: unknown): TOutput | string {
  const r = schema.safeParse(input)
  return r.success ? r.data : r.error.issues.map((i) => i.message).join("; ")
}

function contractFor(config: PersistenceOptions, input: unknown): string {
  const fullSchema = z.object({
    [config.databaseUrlEnvVar]: z.string().min(1),
    ...config.envSchema.shape,
  })
  const read = parseWith(fullSchema as z.ZodObject<z.ZodRawShape>, input)
  return JSON.stringify(read)
}

export async function main(): Promise<void> {
  const alert: PersistenceOptions = { databaseUrlEnvVar: "ALERT_DB", envSchema: z.object({}) }
  const movitaxi: PersistenceOptions = {
    databaseUrlEnvVar: "MOVITAXI_DB",
    envSchema: z.object({ MAPS_KEY: z.string().min(3), RIDES_LIMIT: z.coerce.number().default(5) }),
  }
  console.log(JSON.stringify(readEnv(alert, { ALERT_DB: "postgres://a", OTHER: "x" })))
  console.log(JSON.stringify(readEnv(alert, {})))
  console.log(JSON.stringify(readEnv(movitaxi, { MOVITAXI_DB: "postgres://m", MAPS_KEY: "abcd", RIDES_LIMIT: "9" })))
  console.log(JSON.stringify(readEnv(movitaxi, { MOVITAXI_DB: "postgres://m", MAPS_KEY: "ab" })))
  console.log(JSON.stringify(readEnv(movitaxi, { MOVITAXI_DB: "postgres://m", MAPS_KEY: "abcd" })))
  const override: PersistenceOptions = { databaseUrlEnvVar: "DB", envSchema: z.object({ EXTRA: z.string(), DB: z.coerce.number() }) }
  console.log(JSON.stringify(readEnv(override, { DB: "42", EXTRA: "e" })))
  console.log(contractFor(movitaxi, { MOVITAXI_DB: "postgres://m", MAPS_KEY: "abcd", RIDES_LIMIT: 2 }))
  console.log(contractFor(alert, { ALERT_DB: "" }))
}
