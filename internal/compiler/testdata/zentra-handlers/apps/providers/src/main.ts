// A module's providers as Zentra apps write them: one list, without a
// type, of classes, provider objects of factories of different
// parameters and of values, and spreads of other lists, one of them of
// another file's.
import { ZentraCommandHandlerBase } from "@zentra-os/cqrs"
import { ZentraCommandHandler, ZentraHandlerRuntime } from "@zentra-os/decorators"
import { RequiredText, ValidatedCommand, ZentraCommand } from "@zentra-os/decorators/validation"
import { okAsync, type ResultAsync } from "@zentra-os/result"
import { type ClockPort, clockProviders, clockToken } from "./clock.providers"
import { Greeter, greeterProviders } from "./greeter.providers"

interface StampInput {
  title: string
}

interface Stamp {
  title: string
  at: string
  by: string
  prefix: string
  greeting: string
}

const prefixToken = "notes.prefix"
const authorToken = "notes.author"

interface AuthorPort {
  name(): string
}

class FixedAuthor implements AuthorPort {
  constructor(private readonly prefix: string) {}

  name(): string {
    return this.prefix + "ana"
  }
}

@ZentraCommand("notes.stamp")
class StampCommand extends ValidatedCommand<StampInput> {
  @RequiredText title!: string
}

@ZentraCommandHandler({
  handles: StampCommand,
  id: "notes.stamp",
  inject: { clock: clockToken, author: authorToken, prefix: prefixToken, greeter: Greeter },
})
class StampCommandHandler extends ZentraCommandHandlerBase<StampCommand, Stamp> {
  constructor(
    private readonly clock: ClockPort,
    private readonly author: AuthorPort,
    private readonly prefix: string,
    private readonly greeter: Greeter,
  ) {
    super()
  }

  protected handle(command: StampCommand): ResultAsync<Stamp, Error> {
    return okAsync({ title: command.toPrimitives().title, at: this.clock.now(), by: this.author.name(), prefix: this.prefix, greeting: this.greeter.hi("ana") })
  }
}

const stampHandlers = [StampCommandHandler] as const

export const notesProviders = [
  { provide: prefixToken, useValue: "@" },
  { provide: authorToken, useFactory: (prefix: unknown) => new FixedAuthor(String(prefix)), inject: [prefixToken] },
  ...clockProviders,
  ...greeterProviders,
  ...stampHandlers,
] as const

export async function main(): Promise<void> {
  console.log(notesProviders.length)
  const r = await ZentraHandlerRuntime.run(StampCommandHandler, { title: "Hola" }, { providers: notesProviders })
  console.log(r.isOk() ? JSON.stringify(r.value) : r.error.message)
  const bad = await ZentraHandlerRuntime.run(StampCommandHandler, { title: "" }, { providers: notesProviders })
  console.log(bad.isOk() ? "ok" : bad.error.name)
}
