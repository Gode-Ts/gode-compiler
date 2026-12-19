// Commands and queries as Zentra's scaffold writes them: fields declared
// by validation decorators, made by create(input), which validates.
import {
  BooleanField,
  EnumField,
  NullableText,
  Optional,
  OptionalText,
  PositiveInt,
  RequiredText,
  ValidatedCommand,
  ValidatedQuery,
  ZentraCommand,
  ZentraQuery,
} from "@zentra-os/decorators"

interface CreateTaskInput {
  readonly title: string
  readonly note?: string
  readonly priority: number
  readonly level: string
  readonly owner: string | null
}

@ZentraCommand("tasks.create")
export class CreateTaskCommand extends ValidatedCommand<CreateTaskInput> {
  @RequiredText title!: string
  @OptionalText note?: string
  @PositiveInt priority!: number
  @EnumField(["low", "high"]) level!: string
  @NullableText owner!: string | null

  describe(): string {
    const data = this.toPrimitives()
    return data.title + " (" + data.level + ")"
  }
}

@ZentraQuery("tasks.list")
export class ListTasksQuery extends ValidatedQuery {
  @Optional @RequiredText search?: string
  @Optional @BooleanField done?: boolean
}

function describeInput(input: CreateTaskInput): string {
  return input.title + "/" + input.priority + "/" + (input.note ?? "-") + "/" + (input.owner ?? "nobody")
}

export function tasks(): void {
  const made = CreateTaskCommand.create({ title: "  Buy milk ", priority: "3", level: "low", owner: null as string | null })
  if (made.isOk()) {
    const cmd = made.value
    console.log(cmd.commandName, cmd.describe(), cmd instanceof ValidatedCommand, cmd instanceof CreateTaskCommand)
    console.log(cmd.toPrimitives())
    console.log(describeInput(cmd.toEntity()))
    console.log(cmd)
    console.log(JSON.stringify(cmd))
  }
  const bad = CreateTaskCommand.create({ title: " ", priority: -2, level: "mid" })
  console.log(bad.isErr() ? bad.error.name + ": " + bad.error.message : "ok")
  const none = CreateTaskCommand.create(undefined)
  console.log(none.isErr() ? none.error.message : "ok")
  const q = ListTasksQuery.create(undefined)
  console.log(q.isOk() ? q.value.queryName + " " + JSON.stringify(q.value.toPrimitives()) : q.error.message)
  const q2 = ListTasksQuery.create({ search: " milk ", done: false })
  if (q2.isOk()) {
    console.log(q2.value.toPrimitives())
  }
}
