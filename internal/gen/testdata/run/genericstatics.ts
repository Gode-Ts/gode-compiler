class Box<T> {
  private constructor(public readonly data: T) {}

  static made = 0

  static create<U>(data: U): Box<U> {
    Box.made++
    return new Box(data)
  }
}

class Service {
  static readonly instance = new Service()

  static run<V>(f: () => V): V {
    return Service.instance.run(f)
  }

  run<V>(f: () => V): V {
    return f()
  }
}

export function main(): void {
  const b = Box.create("hola")
  const n = Box.create(3)
  console.log(b.data, n.data + 1, Box.made)
  console.log(Service.run(() => "x"), Service.run(() => 2) + 1)
  more()
}

// A generic class whose method reads another class's static member,
// extended with type arguments before that is known.
class Counter {
  static count = 0

  static next(): number {
    Counter.count++
    return Counter.count
  }
}

abstract class Step<T> {
  run(x: T): string {
    return Counter.next() + ":" + this.show(x)
  }

  protected abstract show(x: T): string
}

class Loud extends Step<string> {
  protected show(x: string): string {
    return x.toUpperCase()
  }
}

export function more(): void {
  const l = new Loud()
  console.log(l.run("a"), l.run("b"), Counter.count)
}
