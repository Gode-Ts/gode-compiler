// Functions passed by name to the built-in array methods, which call them
// with the arguments they take.
function double(n: number): number {
  return n * 2
}

function isEven(n: number): boolean {
  return n % 2 === 0
}

function tag(s: string, i: number): string {
  return i + ":" + s
}

function report(s: string): void {
  console.log("item", s)
}

export function main(): void {
  const nums = [1, 2, 3, 4]
  console.log(nums.map(double).join(","), nums.filter(isEven).join(","), nums.some(isEven), nums.every(isEven))
  console.log(nums.find(isEven), nums.findIndex(isEven))
  const words = ["bb", "a", "ccc"]
  console.log(words.map(tag).join(" "))
  words.forEach(report)
}
