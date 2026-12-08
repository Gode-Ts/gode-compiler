// for (;;) and for (; cond;): the parts left out.
export function main(): void {
  let i = 0
  for (;;) {
    if (++i > 3) break
  }
  let j = 10
  for (; j > 7; j--) {}
  const xs: number[] = []
  for (let k = 0; ; k++) {
    if (k * k > 20) break
    xs.push(k)
  }
  console.log(i, j, xs)
}
