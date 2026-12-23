// A Result-like union read with "in" and as its members.
import type { Result } from "neverthrow";
import { ok, err, ResultAsync } from "neverthrow";

export type ResultLike<TValue, TError = unknown> =
  | Result<TValue, TError>
  | {
      error?: TError;
      isErr(): boolean;
      value?: TValue;
    };

async function unwrapResultLike<TValue>(
  result: Promise<ResultLike<TValue> | TValue> | ResultLike<TValue> | TValue,
): Promise<TValue> {
  const value = await result;
  if (typeof value === "object" && value !== null && "isErr" in value && typeof value.isErr === "function") {
    const resultLike = value as { error?: unknown; isErr(): boolean; value?: TValue };
    if (resultLike.isErr()) {
      return Promise.reject(new Error(String(resultLike.error)));
    }
    return resultLike.value as TValue;
  }
  return value as TValue;
}

interface Rec { id: string; n: number }

class ZentraResult {
  static unwrapLike<TValue>(result: Promise<ResultLike<TValue> | TValue> | ResultLike<TValue> | TValue): Promise<TValue> {
    return unwrapResultLike(result)
  }
}

function toResultAsync<TResult>(result: Result<TResult, Error> | Promise<Result<TResult, Error>>): ResultAsync<TResult, Error> {
  return ResultAsync.fromPromise(
    Promise.resolve(result).then((resolved) => ZentraResult.unwrapLike(resolved as Result<TResult, Error> | TResult)),
    (e) => e as Error,
  )
}

export async function main(): Promise<void> {
  const a = await toResultAsync<Rec | null>(ok({ id: "a", n: 1 }))
  console.log(a.isOk() ? a.value?.id : "err")
  const b = await toResultAsync<Rec | null>(ok(null))
  console.log(b.isOk() ? (b.value === null ? "null" : "rec") : "err")
  const c = await unwrapResultLike<Rec | null>({ id: "c", n: 3 })
  console.log(c?.id ?? "none")
  const d = await unwrapResultLike<Rec | null>(null)
  console.log(d?.id ?? "none")
}
