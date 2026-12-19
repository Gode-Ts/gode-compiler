// The part of Zentra's @zentra-os/logs that the handler runtime reads: it
// runs an operation, and this logger writes nothing.
import type { ResultAsync } from "@zentra-os/result"

export type ZentraLogContext = Record<string, unknown>

export interface ZentraLogger {
  error(fields: Record<string, unknown>, message: string): void
}

export interface ZentraLogRun<T> {
  readonly context: ZentraLogContext
  readonly logger: ZentraLogger
  readonly operation: string
  readonly run: () => ResultAsync<T, Error>
}

export class ZentraLogService {
  static run<T>(input: ZentraLogRun<T>): ResultAsync<T, Error> {
    return input.run()
  }
}
