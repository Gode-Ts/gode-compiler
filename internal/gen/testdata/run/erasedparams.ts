// A generic function whose arguments tell nothing of a type parameter:
// it is its constraint, or unknown. A class read as another class type.
const metaKey = Symbol.for("handler")

type Meta<TInput, TResult> = { id: string; sample?: TInput; last?: TResult }
type HandlerClass<TInput, TResult> = (new (...args: any[]) => unknown) & {
  readonly [metaKey]?: Meta<TInput, TResult>
}

function metaOf<TInput, TResult>(target: HandlerClass<TInput, TResult>): Meta<TInput, TResult> | undefined {
  return target[metaKey]
}

function firstOr<T extends string>(xs: T[], fallback: string): string {
  return xs.length > 0 ? xs[0] : fallback
}

class Create {}

export function main(): void {
  const meta: Meta<unknown, unknown> = { id: "create" }
  Object.defineProperty(Create, metaKey, { value: meta })
  const anyClass: new (...args: any[]) => unknown = Create
  const asHandler = anyClass as HandlerClass<unknown, unknown>
  console.log(metaOf(Create)?.id, metaOf(asHandler)?.id, firstOr([], "none"))
}
