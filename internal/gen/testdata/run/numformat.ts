// toFixed, toPrecision and toString(radix) as V8 writes them; NaN,
// Infinity, Number and Math members; at(), Array.isArray, Array.from and
// Object.entries.

export function main(): void {
  const values = [0, -0, 1, -1, 0.5, 1.5, 2.5, -2.5, 1.005, 1.45, 0.000001234, 123.456, 1e21, 1.23e-7, 99.995, 0.1 + 0.2, 1234.5678, -0.0001, 5e-324, 1.7976931348623157e308, 255, 4.35, 8.345, 10.235]
  for (const v of values) {
    console.log(v, v.toFixed(), v.toFixed(2), v.toFixed(5), v.toPrecision(1), v.toPrecision(3), v.toPrecision(8), v.toString(2), v.toString(16), v.toString(36))
  }
  console.log(NaN, Infinity, -Infinity, (NaN).toFixed(2), Infinity.toString(16), isNaN(NaN), isFinite(Infinity), isFinite(3))
  console.log(Number.isInteger(3), Number.isInteger(3.5), Number.isSafeInteger(2 ** 53), Number.isNaN(0 / 0), Number.isFinite(-Infinity))
  console.log(Number.MAX_SAFE_INTEGER, Number.MIN_SAFE_INTEGER, Number.EPSILON, Number.MAX_VALUE, Number.MIN_VALUE, Number.NaN)
  console.log(Number.parseFloat("3.5kg"), Number.parseInt("42px"), Math.LN2, Math.SQRT1_2, Math.LOG10E)
  console.log(Math.hypot(3, 4), Math.hypot(), Math.hypot(1e200, 1e200), Math.hypot(NaN, Infinity), Math.cbrt(27), Math.log2(8), Math.log10(1000))
  const xs = [10, 20, 30]
  const words = ["a", "b"]
  console.log(xs.at(0), xs.at(-1), xs.at(5), xs.at(-4), words.at(-1), "héllo😀".at(1), "abc".at(-1), "abc".at(9))
  console.log(Array.isArray(xs), Array.from("a😀b").length, Array.from(xs).join(","), Array.from({ length: 4 }, (_, i) => i * i).join(","))
  const counts: Record<string, number> = { b: 2, a: 1, "1": 9 }
  for (const [k, v] of Object.entries(counts)) {
    console.log(k, v)
  }
}
