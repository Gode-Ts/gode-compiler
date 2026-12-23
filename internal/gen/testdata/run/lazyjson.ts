import { z } from "zod/v3"

export type JsonPrimitive = string | number | boolean | null
export type JsonValue = JsonPrimitive | JsonValue[] | { [key: string]: JsonValue }
export type JsonObject = { [key: string]: JsonValue }

export const jsonValueSchema: z.ZodType<JsonValue> = z.lazy(() =>
  z.union([
    z.string(),
    z.number().finite(),
    z.boolean(),
    z.null(),
    z.array(jsonValueSchema),
    z.record(jsonValueSchema),
  ]),
)

export const jsonObjectSchema: z.ZodType<JsonObject> = z.record(jsonValueSchema)

const eventSchema = z.object({
  type: z.string(),
  payload: jsonObjectSchema,
})

function show(input: unknown): string {
  const r = eventSchema.safeParse(input)
  if (r.success) {
    return "ok " + JSON.stringify(r.data)
  }
  return "bad " + r.error.issues.map((i) => i.path.join(".") + ":" + i.code).join(",")
}

export async function main(): Promise<void> {
  const parse = (s: string): unknown => JSON.parse(s)
  console.log(show(parse('{"type":"a","payload":{"n":1,"s":"x","nested":{"list":[1,"two",null,{"deep":[true]}]}}}')))
  console.log(show(parse('{"type":"b","payload":{"bad":[1,{"x":undefined}]}}'.replace("undefined", '"u"'))))
  console.log(show(parse('{"type":"b2","payload":"not an object"}')))
  console.log(show(parse('{"type":"c","payload":{"f":[1,{"g":{}}],"h":[[[]]]}}')))
  console.log(show(parse('{"type":"d","payload":[]}')))
  console.log(show(parse('{"type":"e","payload":{"x":[1,{"y":[2,{"z":{"w":"deep"}}]}]}}')))
  console.log(jsonValueSchema.safeParse(parse("[1,[2,[3]]]")).success, jsonValueSchema.safeParse(Infinity).success, jsonValueSchema.safeParse(parse('{"a":{"b":[{"c":1}]}}')).success)
}
