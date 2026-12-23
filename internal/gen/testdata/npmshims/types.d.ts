declare module "shimprobe" {
  export function describe(input: string, base?: string): string
  export function params(query: string): string
  export function edit(input: string): string
  export function run(): string[]
  export function styles(): string[]
  export function steps(n: number): Promise<string>
  export function timers(): Promise<string>
}
