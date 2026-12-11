export function plural(n: number, w: string): string {
  return n === 1 ? `${n} ${w}` : `${n} ${w}s`
}
