export interface Shape {
  kind: string
  size: number
}

export function area(s: Shape): number {
  return s.size * s.size
}

export type Pair<A, B> = { first: A; second: B }
