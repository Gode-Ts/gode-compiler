// void f() runs f for what it does; a class method's overloads, before
// the method that implements them.
class Registry {
  static describe(x: number): string
  static describe(x: string): string
  static describe(x: number | string): string {
    return typeof x === "number" ? "n" + x : "s" + x
  }

  label(n: number): string
  label(n: number, suffix: string): string
  label(n: number, suffix?: string): string {
    return String(n) + (suffix ?? "")
  }
}

let calls = 0

function track(name: string): number {
  calls++
  console.log("track", name)
  return calls
}

async function later(): Promise<void> {
  console.log("later ran")
}

export async function main(): Promise<void> {
  void track("a")
  void track("b")
  console.log(calls, Registry.describe(1), Registry.describe("x"), new Registry().label(2), new Registry().label(3, "!"))
  void later()
  await Promise.resolve()
  console.log("done", void 0)
}
