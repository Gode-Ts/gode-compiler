// A typed const whose functions name it: providers whose factory reads
// the providers, as a DI registry's are written.
interface Registration {
  readonly provide: string
  readonly useFactory: () => string
}

function run(name: string, ctx: { readonly providers: readonly Registration[] }): string {
  return `${name}:${ctx.providers.map((p) => p.provide).join("+")}`
}

export const providers: readonly Registration[] = [
  { provide: "repo", useFactory: () => "db" },
  { provide: "consumer", useFactory: () => run("get", { providers }) },
]

export function main(): void {
  for (const p of providers) console.log(p.provide, p.useFactory())
}
