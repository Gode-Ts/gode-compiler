// A value that is a Result or an object like one (isErr in it), unwrapped.
import type { Result } from "neverthrow";
import { ok, err } from "neverthrow";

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

export async function main(): Promise<void> {
  const u = await unwrapResultLike<unknown>(ok(5))
  console.log(u)
  await unwrapResultLike<void>(undefined)
  const s = await unwrapResultLike<string>("plain")
  console.log(s)
  const r: Rec = { id: "a", n: 1 }
  const got = await unwrapResultLike<Rec>(r)
  console.log(got.id, got.n)
  const okr: Result<Rec, string> = ok({ id: "b", n: 2 })
  const p = await unwrapResultLike<Rec>(okr)
  console.log(p.id, p.n)
  try {
    const bad: Result<Rec, string> = err("nope")
    await unwrapResultLike<Rec>(bad)
  } catch (e) {
    console.log("caught", (e as Error).message)
  }
}
