// JSON.stringify writes what a class's toJSON() returns: inherited,
// overridden, nested in properties and arrays, held as unknown, indented.
class Money {
  constructor(public cents: number, public currency: string) {}
  toJSON(): string {
    return `${(this.cents / 100).toFixed(2)} ${this.currency}`
  }
}

class Entity {
  constructor(public id: number) {}
  label(): string {
    return "entity"
  }
  toJSON(): { id: number; label: string } {
    return { id: this.id, label: this.label() }
  }
}

class User extends Entity {
  constructor(id: number, public name: string, private secret: string) {
    super(id)
  }
  label(): string {
    return "user:" + this.name
  }
}

class Admin extends User {
  toJSON(): { id: number; label: string } {
    return { id: -this.id, label: "admin" }
  }
}

interface Order {
  total: Money
  items: Money[]
  owner?: Entity
}

export function main(): void {
  const o: Order = { total: new Money(1999, "EUR"), items: [new Money(5, "USD"), new Money(120050, "JPY")], owner: new User(7, "ana", "pw") }
  console.log(JSON.stringify(o))
  const people: Entity[] = [new Entity(1), new User(2, "bo", "x"), new Admin(3, "root", "y")]
  console.log(JSON.stringify(people))
  console.log(JSON.stringify({ who: people[2], at: new Money(1, "GBP") }, null, 2))
  const held: unknown = new Admin(9, "z", "")
  console.log(JSON.stringify(held), JSON.stringify([held, held]))
  console.log(people[1], JSON.stringify(new Money(-5, "ARS")))
}
