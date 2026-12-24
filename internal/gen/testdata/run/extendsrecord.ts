// An interface that extends Record<string, unknown>: the object of its
// properties, which passes where a Record<string, unknown> is read.
interface EmailPayload extends Record<string, unknown> {
  readonly deduplicationKey: string
  readonly subject: string
  readonly attempts: number
}

function publish(topic: string, data: Record<string, unknown>): string {
  return `${topic}: ${Object.keys(data).join(",")} = ${JSON.stringify(data)}`
}

function payload(key: string): EmailPayload {
  return { deduplicationKey: key, subject: "Hola", attempts: 0 }
}

export function main(): void {
  const p = payload("k1")
  console.log(p.subject.toUpperCase(), p.attempts + 1)
  console.log(publish("email", p))
}
