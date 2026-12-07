// Names declared again further down, in ways JavaScript accepts: a loop
// variable, an inner block's own variable, and a closure that captures an
// earlier name.
const total = 100

function loopThenConst(xs: number[]): number {
  let sum = 0
  for (const v of xs) {
    sum += v
  }
  const v = 10
  return sum + v
}

function innerShadow(): number {
  const n = total + 1
  {
    const total = 7
    console.log(total)
  }
  return n
}

function siblings(flag: boolean): string {
  if (flag) {
    const tag = "yes"
    return tag
  }
  const tag = "no"
  return tag
}

function capture(): number {
  const base = 3
  const twice = (): number => base * 2
  const result = twice()
  return result + total
}

export function main(): void {
  console.log(loopThenConst([1, 2]), innerShadow(), siblings(true), siblings(false), capture())
}
