// Classes: a tree with parent links narrowed by this.parent !== null,
// constructors and methods that throw, async methods, chaining, statics
// holding a Map, and instances sorted and kept in a Map.

class TreeNode {
  children: TreeNode[] = []
  parent: TreeNode | null = null
  constructor(public name: string) {}
  add(child: TreeNode): TreeNode {
    child.parent = this
    this.children.push(child)
    return this
  }
  depth(): number {
    return this.parent === null ? 0 : this.parent.depth() + 1
  }
  walk(visit: (n: TreeNode) => void): void {
    visit(this)
    this.children.forEach((c) => c.walk(visit))
  }
  find(name: string): TreeNode | undefined {
    if (this.name === name) return this
    for (const c of this.children) {
      const f = c.find(name)
      if (f) return f
    }
    return undefined
  }
}

class Account {
  private balance = 0
  readonly history: string[] = []
  constructor(readonly owner: string, initial: number) {
    if (initial < 0) throw new Error("negative initial balance")
    this.balance = initial
  }
  withdraw(amount: number): number {
    if (amount > this.balance) {
      throw new Error(`insufficient funds: ${this.balance} < ${amount}`)
    }
    this.balance -= amount
    this.history.push(`-${amount}`)
    return this.balance
  }
  async deposit(amount: number): Promise<number> {
    this.balance += amount
    this.history.push(`+${amount}`)
    return this.balance
  }
  get total(): number {
    return this.balance
  }
}

class Builder {
  private parts: string[] = []
  add(p: string): Builder {
    this.parts.push(p)
    return this
  }
  build(): string {
    return this.parts.join("-")
  }
}

class Registry {
  static items = new Map<string, number>()
  static register(name: string): number {
    const id = Registry.items.size + 1
    Registry.items.set(name, id)
    return id
  }
}

export async function main(): Promise<void> {
  const root = new TreeNode("root")
  const a = new TreeNode("a")
  root.add(a).add(new TreeNode("b"))
  a.add(new TreeNode("a1"))
  const names: string[] = []
  root.walk((n) => names.push(`${n.name}@${n.depth()}`))
  console.log(names.join(" "), root.find("a1")?.depth(), root.find("zz")?.name)
  const acc = new Account("ana", 100)
  console.log(acc.withdraw(30), await acc.deposit(5), acc.total, acc.history, acc.owner)
  try {
    acc.withdraw(1000)
  } catch (e) {
    console.log("caught:", e.message)
  }
  try {
    const bad = new Account("bob", -1)
    console.log(bad.total)
  } catch (e) {
    console.log("caught:", e.message)
  }
  console.log(new Builder().add("x").add("y").add("z").build())
  console.log(Registry.register("one"), Registry.register("two"), Registry.items)
  const accounts = [new Account("z", 3), new Account("m", 9), new Account("k", 1)]
  accounts.sort((p, q) => p.total - q.total)
  console.log(accounts.map((x) => x.owner).join(","), accounts[0])
  const byName = new Map<string, Account>()
  for (const x of accounts) byName.set(x.owner, x)
  console.log(byName.get("m")?.total, byName.has("q"))
}
