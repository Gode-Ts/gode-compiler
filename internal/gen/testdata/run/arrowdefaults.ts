// Default parameter values of arrows kept as values.

type Opts = { sep: string }
export function main(): void {
  const greet = (name: string, greeting = "Hello", punct: string = "!"): string => `${greeting}, ${name}${punct}`
  console.log(greet("Ana"), greet("Bo", "Hi"), greet("Cy", "Hey", "?"), greet("Di", undefined, "."))
  const range = (n: number, start = 0, step = 1): number[] => {
    const out: number[] = []
    for (let i = start; i < n; i += step) out.push(i)
    return out
  }
  console.log(range(3), range(6, 2), range(10, 1, 3))
  const join = (xs: string[], o: Opts = { sep: "," }): string => xs.join(o.sep)
  console.log(join(["a", "b"]), join(["a", "b"], { sep: " | " }))
  const scale = (x: number, factor: number = x * 2): number => x * factor
  console.log(scale(3), scale(3, 1))
  const flags = (on = true): string => (on ? "on" : "off")
  console.log(flags(), flags(false))
}
