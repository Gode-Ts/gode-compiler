// toString() of class instances in template strings, concatenation,
// String() and join, dispatched to the instance's class; arrays made
// anew in each iteration of a loop, pushed to and then stored.

class Money {
  constructor(private cents: number) {}
  toString(): string {
    return `$${(this.cents / 100).toFixed(2)}`
  }
}
class Animal {
  constructor(protected name: string) {}
  toString(): string {
    return `Animal(${this.name})`
  }
}
class Dog extends Animal {
  toString(): string {
    return `Dog(${this.name}) < ${super.toString()}`
  }
}
function main1(): void {
  const m = new Money(1234)
  const zoo: Animal[] = [new Animal("cat"), new Dog("rex")]
  console.log(`total: ${m}`, "m=" + m, String(m), m.toString())
  console.log(zoo.map((a) => `${a}`).join("; "), zoo.join(" | "), [new Money(5)].join())
}

function main2(): void {
  const out: number[][] = []
  for (let i = 0; i < 3; i++) {
    const row: number[] = []
    for (let j = 0; j < 3; j++) row.push(i * j)
    out.push(row)
  }
  const groups: string[][] = []
  for (const w of ["a", "bb", "cc", "d"]) {
    const g: string[] = [w]
    g.push("!")
    groups.push(g)
  }
  console.log(out, groups)
}

export function main(): void {
  main1()
  main2()
}
