// Array sort, toSorted, reverse and toReversed: in place and stable, by
// text without a compare function, and with function values.

interface Person {
  name: string
  age: number
}

function byAge(a: Person, b: Person): number {
  return a.age - b.age
}

function sortInPlace(xs: number[]): void {
  xs.sort((a, b) => b - a)
}

export function main(): void {
  const nums = [10, 9, 1, 100, -5, 2.5, 25]
  const same = nums.sort()
  console.log(nums.join(","), same.join(","), [3, 1, 2].sort((a, b) => a - b).join(","))
  const words = ["banana", "Apple", "cherry", "apple", "Éclair", "zebra", "😀", "￿", "b"]
  console.log(words.toSorted().join(" "), words[0])
  console.log(words.sort((a, b) => a.length - b.length).join(" "))
  const people: Person[] = [{ name: "ana", age: 30 }, { name: "bo", age: 25 }, { name: "cy", age: 30 }, { name: "di", age: 25 }]
  const byName = people.toSorted((a, b) => (a.name < b.name ? 1 : a.name > b.name ? -1 : 0))
  people.sort(byAge)
  console.log(people.map((p) => p.name).join(","), byName.map((p) => p.name).join(","))
  const xs = [1, 5, 3]
  sortInPlace(xs)
  console.log(xs.join(","), xs.reverse().join(","), xs.join(","), xs.toReversed().join(","), xs.join(","))
  console.log([true, false, true].sort().join(","), [0.1, 1e21, -0, 3].sort().join(","))
  const empty: string[] = []
  console.log(empty.sort().length, JSON.stringify([2, 1].toSorted()), [5, 1, 4].sort((a, b) => (a > b ? 1 : -1)).join(""))
}
