// The part of Zentra's @zentra-os/cqrs that handlers extend.
import type { Result, ResultAsync } from "@zentra-os/result"

export type ZentraCqrsKind = "command" | "query"

export interface ZentraCqrsInputClass<TInput> {
  create(input: unknown): Result<TInput, Error>
}

export interface ZentraCommand {
  readonly commandName: string
}

export interface ZentraQuery {
  readonly queryName: string
}

export interface ZentraCqrsHandler<TInput, TResult> {
  execute(input: TInput): ResultAsync<TResult, Error>
}

export abstract class ZentraCommandHandlerBase<TCommand extends ZentraCommand, TResult>
  implements ZentraCqrsHandler<TCommand, TResult>
{
  execute(command: TCommand): ResultAsync<TResult, Error> {
    return this.handle(command)
  }

  protected abstract handle(command: TCommand): ResultAsync<TResult, Error>
}

export abstract class ZentraQueryHandlerBase<TQuery extends ZentraQuery, TResult>
  implements ZentraCqrsHandler<TQuery, TResult>
{
  execute(query: TQuery): ResultAsync<TResult, Error> {
    return this.handle(query)
  }

  protected abstract handle(query: TQuery): ResultAsync<TResult, Error>
}
