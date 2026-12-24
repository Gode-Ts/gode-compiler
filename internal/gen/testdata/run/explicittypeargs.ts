// A type argument written is not inferred again: keep<Tagged>(...) of a
// parameter T & { tag: string } is of the T written, its tag kept, as
// TypeScript reads it; inferring T from the argument would leave the tag
// out.
interface Tagged {
  readonly id: number
  readonly tag: string
}

function keep<T extends object>(input: T & { tag: string }): T[] {
  return [input]
}

export async function main(): Promise<void> {
  const kept = keep<Tagged>({ id: 1, tag: "a" })
  console.log(kept.length, kept[0]?.id, kept[0]?.tag)
}
