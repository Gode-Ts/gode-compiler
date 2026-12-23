interface Box {
  readonly n: number
  open(): void
}

export function main(): void {
  const b: Box = { n: 1, open() {} }
  const rec: Record<string, unknown> = { ...b, f: () => 1 }
  const arr: unknown[] = [() => 2, 3]
  console.log(JSON.stringify(rec), JSON.stringify(arr), JSON.stringify(b))
}
