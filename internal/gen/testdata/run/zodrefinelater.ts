import { z } from "zod"

export const brandSchema = z.enum(["movitaxi", "apex"])
export type Brand = z.infer<typeof brandSchema>

function isPrivate(hostname: string): boolean {
  return hostname === "localhost" || hostname.endsWith(".local")
}

export const localUrlSchema = z
  .string()
  .trim()
  .refine((value) => {
    const host = value.split(":")[0]
    return host.length > 0 && isPrivate(host)
  }, "must be private")
export type LocalUrl = z.infer<typeof localUrlSchema>

export const configSchema = z.object({ brand: brandSchema, url: localUrlSchema })
export type Config = z.infer<typeof configSchema>

export async function main(): Promise<void> {
  const c: Config = { brand: "apex", url: "printer.local" }
  console.log(configSchema.safeParse(c).success, localUrlSchema.safeParse("example.com").success)
}
