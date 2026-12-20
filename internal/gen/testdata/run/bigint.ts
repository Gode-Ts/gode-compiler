// bigint: literals, arithmetic, comparisons with numbers, BigInt() and
// Number(), and the errors Node throws.
interface Line {
  unitAmountMinor: number
  quantity: number
  prorateNumerator: number
  prorateDenominator: number
}

function lineTotal(line: Line): bigint {
  return (
    (BigInt(line.unitAmountMinor) * BigInt(line.quantity) * BigInt(line.prorateNumerator) * 2n +
      BigInt(line.prorateDenominator)) /
    (2n * BigInt(line.prorateDenominator))
  )
}

function cents(values: (number | null)[]): bigint {
  return values.reduce<bigint>((s, v) => s + BigInt(Math.round((v ?? 0) * 100)), 0n)
}

export function main(): void {
  const total = lineTotal({ unitAmountMinor: 1999, quantity: 3, prorateNumerator: 10, prorateDenominator: 30 })
  console.log(total, String(total), `${total}`, total.toString(), Number(total) + 1, typeof total)
  const c = cents([1.25, null, 3.335, 10])
  console.log(c, c > BigInt(Number.MAX_SAFE_INTEGER), c > 1000, c <= 1460, c === 1459n, c !== 1460n)
  let allocated = 0n
  for (const q of [3, 4, 5]) {
    allocated += (c * BigInt(q)) / 12n
  }
  console.log(allocated, -allocated, allocated % 7n, 2n ** 64n, (-7n) / 2n, (-7n) % 2n)
  const maybe: bigint | null = Math.random() > 2 ? 1n : null
  console.log(Number(maybe ?? 0n), maybe === null, 0xffn, 1_000n)
  try {
    BigInt(1.5)
  } catch (e) {
    console.log(e instanceof RangeError, e instanceof Error ? e.message : "")
  }
  try {
    console.log(BigInt("12"), BigInt(" 0x10 "), BigInt(""), BigInt(true))
    BigInt("1.5")
  } catch (e) {
    console.log(e instanceof SyntaxError, e instanceof Error ? e.message : "")
  }
  try {
    console.log(1n / 0n)
  } catch (e) {
    console.log(e instanceof RangeError, e instanceof Error ? e.message : "")
  }
  console.log([1n, 2n], { amount: 5n })
}
