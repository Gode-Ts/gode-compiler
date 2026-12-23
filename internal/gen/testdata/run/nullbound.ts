// A generic call whose T only a ResultAsync<null, E> tells, in a class of
// a TResult bound to null: T is null.
import { okAsync, type ResultAsync } from "neverthrow"

function logged<T>(input: { operation: string; run: () => ResultAsync<T, Error> }): ResultAsync<T, Error> {
  return input.run().map((value) => {
    console.log("ran", input.operation)
    return value
  })
}

abstract class HandlerBase<TInput, TResult> {
  protected executeWithLog(input: { operation: string; run: () => ResultAsync<TResult, Error> }): ResultAsync<TResult, Error> {
    return logged({
      operation: input.operation,
      run: () => input.run(),
    })
  }

  abstract execute(input: TInput): ResultAsync<TResult, Error>
}

class Ping extends HandlerBase<string, null> {
  execute(input: string): ResultAsync<null, Error> {
    return this.executeWithLog({ operation: "ping " + input, run: () => okAsync(null) })
  }
}

export async function main(): Promise<void> {
  const r = await new Ping().execute("x")
  console.log(r.isOk() && r.value === null)
}
