// Optional calls: f?.(x) of a name or a property path.
export function main(): void {
  const f: ((n: number) => number) | undefined = Math.random() > 2 ? undefined : (n) => n * 2
  console.log(f?.(3))
  const g: (() => void) | undefined = undefined
  g?.()
}
