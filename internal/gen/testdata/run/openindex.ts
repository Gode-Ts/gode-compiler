// An interface of named properties and an index of unknowns,
// [key: string]: unknown: the object of its properties, of their types.
interface Audience {
  readonly brandId: string
  readonly productId: string
}

export interface EventData<TPayload = unknown> {
  readonly [key: string]: unknown
  readonly audience: Audience
  readonly payload: TPayload
}

function parse(input: { brandId: string }): EventData {
  return { audience: { brandId: input.brandId, productId: "movitaxi" }, payload: { n: 1 } }
}

export function main(): void {
  const data = parse({ brandId: "apex" })
  const { brandId } = data.audience
  console.log(brandId, data.audience.productId, JSON.stringify(data))
}
