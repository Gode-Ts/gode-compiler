// Generic classes that extend generic classes, and a generic function never
// called whose body gode would not compile.
interface Named {
  readonly name: string
}

abstract class Handler<TInput, TResult> {
  private readonly calls: string[] = []

  protected constructor(private readonly prefix: string) {}

  protected log(line: string): void {
    this.calls.push(this.prefix + line)
  }

  history(): string {
    return this.calls.join(" | ")
  }

  abstract execute(input: TInput): TResult
}

abstract class NamedHandler<TInput extends Named, TResult> extends Handler<TInput, TResult> {
  constructor(prefix: string) {
    super(prefix)
  }

  execute(input: TInput): TResult {
    this.log("run " + input.name)
    return this.handle(input)
  }

  protected abstract handle(input: TInput): TResult
}

class Greet implements Named {
  constructor(readonly name: string) {}
}

class GreetHandler extends NamedHandler<Greet, string> {
  constructor() {
    super("> ")
  }
  protected handle(input: Greet): string {
    return "hola " + input.name
  }
}

class Box<T> {
  constructor(readonly value: T) {}
}

class LabeledBox<T> extends Box<T> {
  constructor(value: T, readonly label: string) {
    super(value)
  }
  show(): string {
    return this.label + "=" + String(this.value)
  }
}

function unused<T>(x: T): T {
  class Local {
    v = 1
  }
  return x
}

export function main(): void {
  const h = new GreetHandler()
  console.log(h.execute(new Greet("ana")), h.execute(new Greet("bea")))
  console.log(h.history())
  const b = new LabeledBox<number>(3, "n")
  const c = new LabeledBox<string>("x", "s")
  console.log(b.show(), c.show(), b.value + 1, c.value.length)
}
