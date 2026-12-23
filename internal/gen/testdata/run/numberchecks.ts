// Number.isFinite, isInteger, isSafeInteger and isNaN of an unknown or of
// a number that may be missing: false of what is not a number.
type Suggestion = { label: string; latitude: number; longitude: number }

function parse(value: string): Suggestion[] {
  const parsed = JSON.parse(value) as unknown
  if (!Array.isArray(parsed)) return []
  return parsed.flatMap((item): Suggestion[] => {
    if (!item || typeof item !== "object") return []
    const candidate = item as { label?: unknown; latitude?: unknown; longitude?: unknown }
    if (typeof candidate.label !== "string" || !Number.isFinite(candidate.latitude) || !Number.isFinite(candidate.longitude)) {
      return []
    }
    return [{ label: candidate.label, latitude: candidate.latitude as number, longitude: candidate.longitude as number }]
  })
}

export function main(): void {
  console.log(JSON.stringify(parse('[{"label":"A","latitude":-34.6,"longitude":-58.4},{"label":"B","latitude":"x","longitude":1},{"label":"C"},3]')))
  const values = JSON.parse('[1.5, 2, "3", null, 9007199254740993, true]') as unknown[]
  console.log(values.map((v) => [Number.isInteger(v), Number.isSafeInteger(v), Number.isNaN(v), Number.isFinite(v)].join("/")).join(" "))
  const maybe: number | undefined = values.length > 10 ? 1 : undefined
  console.log(Number.isFinite(maybe), Number.isInteger(maybe))
}
