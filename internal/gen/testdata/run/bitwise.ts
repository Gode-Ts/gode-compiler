// Bitwise operators on 32-bit integers, as JavaScript converts numbers;
// charCodeAt, codePointAt, String.fromCharCode and fromCodePoint.

function hash(s: string): number {
  let h = 0
  for (let i = 0; i < s.length; i++) {
    h = (h << 5) - h + s.charCodeAt(i)
    h |= 0
  }
  return h >>> 0
}
export function main(): void {
  console.log(hash("hello"), hash("The quick brown fox"), hash(""))
  console.log(5 & 3, 5 | 3, 5 ^ 3, ~5, ~-1, 1 << 31, -16 >> 2, -16 >>> 2, 2 ** 32 | 0, 3.7 | 0, -3.7 | 0)
  let x = 0xff
  x &= 0x0f
  x <<= 4
  x ^= 1
  x >>= 1
  let y = -1
  y >>>= 28
  console.log(x, y, NaN | 0, Infinity >> 1, (2 ** 40 + 5) | 0)
  main2()
}

function main2(): void {
  const s = "héllo 😀!"
  const codes: number[] = []
  for (let i = 0; i < s.length; i++) codes.push(s.charCodeAt(i))
  console.log(codes, s.charCodeAt(99), s.codePointAt(6), s.codePointAt(7), s.codePointAt(50))
  console.log(String.fromCharCode(72, 105, 0x1f600 & 0xffff), String.fromCodePoint(0x1f600, 65), String.fromCharCode(...[97, 98]))
  const rot13 = (t: string) => t.replace(/[a-z]/g, (c) => String.fromCharCode(((c.charCodeAt(0) - 97 + 13) % 26) + 97))
  console.log(rot13("hello"))
}
