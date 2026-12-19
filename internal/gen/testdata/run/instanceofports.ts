// instanceof of a port's value, and of a generic class, as a runtime tells
// what kind of handler it holds.
interface Handler<TInput, TResult> {
  execute(input: TInput): TResult
}

abstract class CommandBase<TCommand, TResult> implements Handler<TCommand, TResult> {
  execute(command: TCommand): TResult {
    return this.handle(command)
  }
  protected abstract handle(command: TCommand): TResult
}

abstract class QueryBase<TQuery, TResult> implements Handler<TQuery, TResult> {
  execute(query: TQuery): TResult {
    return this.handle(query)
  }
  protected abstract handle(query: TQuery): TResult
}

class Create extends CommandBase<string, number> {
  protected handle(command: string): number {
    return command.length
  }
}

class List extends QueryBase<number, string> {
  protected handle(query: number): string {
    return "n" + query
  }
}

class Loose implements Handler<unknown, unknown> {
  execute(input: unknown): unknown {
    return input
  }
}

function kind(handler: Handler<unknown, unknown>): string {
  if (handler instanceof CommandBase) {
    return "command"
  }
  if (handler instanceof QueryBase) {
    return "query"
  }
  return handler instanceof Loose ? "loose" : "other"
}

function kindOf(value: unknown): string {
  return value instanceof CommandBase ? "command" : value instanceof QueryBase ? "query" : "none"
}

export function main(): void {
  const handlers: Handler<unknown, unknown>[] = [new Create() as unknown as Handler<unknown, unknown>, new List() as unknown as Handler<unknown, unknown>, new Loose()]
  console.log(handlers.map(kind).join(","))
  console.log(kindOf(new Create()), kindOf(new List()), kindOf(new Loose()), kindOf("x"))
  console.log(new Create().execute("abc"), new List().execute(2))
}
