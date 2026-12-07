// Inheritance: an abstract class, overriding with dispatch from the base
// class's methods and getters, super calls and getters, three levels,
// a field declared again with another initializer, instanceof
// narrowing, and console.log and JSON of instances held as the base.

abstract class Shape {
  static count = 0
  readonly id: number
  constructor(public name: string) {
    Shape.count++
    this.id = Shape.count
  }
  abstract area(): number
  get label(): string {
    return `${this.name}#${this.id}`
  }
  describe(): string {
    return `${this.label} area=${this.area().toFixed(2)} kind=${this.kind()}`
  }
  kind(): string {
    return "shape"
  }
}

class Circle extends Shape {
  constructor(public r: number) {
    super("circle")
  }
  area(): number {
    return Math.PI * this.r * this.r
  }
  kind(): string {
    return "round " + super.kind()
  }
}

class Rect extends Shape {
  w: number
  h: number
  constructor(w: number, h: number) {
    super("rect")
    this.w = w
    this.h = h
  }
  area(): number {
    return this.w * this.h
  }
}

class Square extends Rect {
  constructor(side: number) {
    super(side, side)
    this.name = "square"
  }
  kind(): string {
    return "regular " + super.kind()
  }
  get label(): string {
    return "[" + super.label + "]"
  }
}

class Animal {
  sound = "..."
  constructor(public name: string) {}
  speak(): string {
    return `${this.name} says ${this.sound}`
  }
}
class Dog extends Animal {
  sound = "woof"
  tricks: string[] = []
  learn(t: string): Dog {
    this.tricks.push(t)
    return this
  }
}

function total(shapes: Shape[]): number {
  let t = 0
  for (const s of shapes) t += s.area()
  return t
}

function describeAnimal(a: Animal | null): string {
  if (a instanceof Dog) {
    return `dog ${a.name} knows ${a.tricks.length}`
  }
  if (a === null) return "nobody"
  return a.speak()
}

export function main(): void {
  const shapes: Shape[] = [new Circle(1), new Rect(2, 3), new Square(2)]
  for (const s of shapes) console.log(s.describe())
  console.log(total(shapes).toFixed(3), Shape.count)
  console.log(shapes[2] instanceof Rect, shapes[0] instanceof Rect, shapes[2] instanceof Square)
  console.log(shapes)
  console.log(JSON.stringify(shapes))
  const d = new Dog("rex").learn("sit").learn("roll")
  const a: Animal = d
  console.log(a.speak(), describeAnimal(a), describeAnimal(new Animal("cat")), describeAnimal(null))
  console.log(d, a instanceof Dog, d instanceof Animal)
  const animals: Animal[] = [d, new Animal("cow")]
  console.log(animals.map((x) => x.speak()).join("; "))
}
