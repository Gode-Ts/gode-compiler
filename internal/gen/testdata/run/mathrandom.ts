// Math.random next to a name rand of the program's own: crypto-strong
// numbers in [0, 1), as Node's.
const rand = "own"

export function main(): void {
  let inRange = true
  const seen = new Set<number>()
  for (let i = 0; i < 1000; i++) {
    const x = Math.random()
    inRange = inRange && x >= 0 && x < 1
    seen.add(Math.floor(x * 10))
  }
  console.log(rand, inRange, seen.size)
}
