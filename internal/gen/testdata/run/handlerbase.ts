// Command handlers as CQRS packages write them: a generic abstract base
// whose handle returns a Result, a ResultAsync or a promise of one, which
// a subclass overrides returning ok(...) or a ResultAsync; the run turns
// any of them into a ResultAsync. map and match with callbacks of nothing,
// for a Result<void>, and T read from a zod schema's ZodType<T>.
import { err, errAsync, ok, okAsync, Result, ResultAsync } from "neverthrow"
import { z, type ZodType } from "zod/v3"

type HandlerResult<T> = Result<T, Error> | ResultAsync<T, Error> | Promise<Result<T, Error> | ResultAsync<T, Error>>

type ResultLike<TValue> = Result<TValue, unknown> | { error?: unknown; isErr(): boolean; value?: TValue }

function toError(cause: unknown): Error {
  return cause instanceof Error ? cause : new Error(String(cause))
}

async function unwrapLike<TValue>(result: ResultLike<TValue> | TValue): Promise<TValue> {
  const value = await result
  if (typeof value === "object" && value !== null && "isErr" in value && typeof value.isErr === "function") {
    const like = value as { error?: unknown; isErr(): boolean; value?: TValue }
    if (like.isErr()) {
      return Promise.reject(toError(like.error))
    }
    return like.value as TValue
  }
  return value as TValue
}

function unwrapAsync<TValue>(result: ResultAsync<TValue, Error>): Promise<TValue> {
  return result.match<TValue, never>(
    (value) => value,
    (error) => Promise.reject(error) as never,
  )
}

function toResultAsync<TResult>(result: HandlerResult<TResult>): ResultAsync<TResult, Error> {
  return ResultAsync.fromPromise(
    Promise.resolve(result).then((resolved) => unwrapLike(resolved as Result<TResult, Error> | TResult)),
    toError,
  )
}

const log: string[] = []

function run<TValue>(operation: string, f: () => ResultAsync<TValue, Error>): ResultAsync<TValue, Error> {
  return ResultAsync.fromPromise<TValue, Error>(
    Promise.resolve().then(() => unwrapAsync(f())),
    toError,
  )
    .map((value) => {
      log.push(operation + " ok")
      return value
    })
    .mapErr((error) => {
      log.push(operation + " failed: " + error.message)
      return error
    })
}

interface Command {
  readonly commandName: string
}

abstract class HandlerBase<TCommand extends Command, TResult = unknown> {
  execute(command: TCommand): ResultAsync<TResult, Error> {
    return run(command.commandName, () => toResultAsync(this.handle(command)))
  }

  protected abstract handle(command: TCommand): HandlerResult<TResult>
}

class Validated<T> {
  private constructor(readonly data: T) {}

  static create<TInput>(schema: ZodType<TInput>, input: unknown): Result<Validated<TInput>, Error> {
    const parsed = schema.safeParse(input)
    if (!parsed.success) {
      return err(new Error(parsed.error.issues.map((i) => i.message).join("; ")))
    }
    return ok(parsed.data).map((data) => new Validated(data))
  }
}

interface Task {
  readonly id: string
  readonly title: string
}

class CreateTask implements Command {
  readonly commandName = "tasks.create"
  constructor(readonly title: string) {}
}

class Ping implements Command {
  readonly commandName = "tasks.ping"
}

const tasks: Task[] = []

class CreateTaskHandler extends HandlerBase<CreateTask, Task> {
  protected handle(command: CreateTask): ResultAsync<Task, Error> {
    if (command.title === "") {
      return errAsync(new Error("empty title"))
    }
    const task: Task = { id: "t" + (tasks.length + 1), title: command.title }
    tasks.push(task)
    return okAsync(task)
  }
}

class CountHandler extends HandlerBase<Ping, number> {
  protected handle(_command: Ping) {
    return ok(tasks.length)
  }
}

class PingHandler extends HandlerBase<Ping, void> {
  protected handle(_command: Ping): ResultAsync<void, Error> {
    return okAsync(undefined)
  }
}

class BrokenHandler extends HandlerBase<Ping, string> {
  protected handle(_command: Ping): ResultAsync<string, Error> {
    throw new Error("boom")
  }
}

const TaskInput = z.object({ title: z.string().min(1) })

export async function main(): Promise<void> {
  const create = new CreateTaskHandler()
  const a = await create.execute(new CreateTask("Buy bread"))
  console.log(a.isOk() ? a.value.id + " " + a.value.title : a.error.message)
  const b = await create.execute(new CreateTask(""))
  console.log(b.isOk() ? b.value.id : b.error.message)
  const n = await new CountHandler().execute(new Ping())
  console.log(n.isOk() ? n.value : -1)
  const p = await new PingHandler().execute(new Ping())
  console.log(p.isOk())
  const x = await new BrokenHandler().execute(new Ping())
  console.log(x.isOk() ? x.value : x.error.message)
  const v = Validated.create(TaskInput, { title: "Read" })
  console.log(v.isOk() ? v.value.data.title : v.error.message)
  const w = Validated.create(TaskInput, { title: "" })
  console.log(w.isOk() ? w.value.data.title : w.error.message)
  console.log(log.join(" | "))
}
