// value as Payload, of a Partial<Payload> whose properties were checked:
// the object of each property, those of the interface it extends too.
interface StoredImage {
  bucket: string
  sizeBytes: number
}

type Subject = "driver" | "passenger"

interface Payload extends StoredImage {
  subjectType: Subject
  issuedAt: number
}

function decode(text: string): Payload {
  const value = JSON.parse(text) as Partial<Payload>
  if (
    typeof value.bucket !== "string" ||
    typeof value.sizeBytes !== "number" ||
    (value.subjectType !== "driver" && value.subjectType !== "passenger") ||
    typeof value.issuedAt !== "number"
  ) {
    throw new Error("invalid")
  }
  return value as Payload
}

export function main(): void {
  const p = decode('{"bucket":"b","sizeBytes":12,"subjectType":"driver","issuedAt":5}')
  console.log(p.bucket, p.sizeBytes + 1, p.subjectType, p.issuedAt, JSON.stringify(p))
  try {
    decode('{"bucket":"b"}')
  } catch (e) {
    console.log((e as Error).message)
  }
}
