declare module "greet" {
  export type Person = { name: string, age: number, tags: string[], nick?: string }
  export type Options = { punct?: string }
  export default function greet(name: string, opts?: Options): string
  export function shout(s: string): string
  export function describe(p: Person): string
  export function maybe(n: number): string | null
  export function total(xs: number[]): number
  export function failing(): void
  export function later(x: number): Promise<number>
  export function rejects(): Promise<string>
  export function people(): Person[]
  export function stats(): Record<string, number>
  export const counter: { next(): number, reset(): void }
  export function configure(o: { prefix: string }): void
  export function tag(s: string): string
}

declare module "shapes" {
  export function area(w: number, h: number): number
  export default function perimeter(w: number, h: number): number
  export class Box {
    constructor(w: number, h: number)
    scale(k: number): Box
    grow(dw: number, dh?: number): this
    readonly area: number
    label(unit?: string): string
  }
}
