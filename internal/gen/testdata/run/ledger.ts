// A ledger: accounts with private fields, a transaction log with a
// generator, monthly statements, currency formatting and an audit.

type Currency = "USD" | "EUR"

interface TxInput {
  from?: string
  to?: string
  amount: number
  memo?: string
  at?: string
}

interface Tx extends Required<Omit<TxInput, "from" | "to">> {
  id: number
  from: string | null
  to: string | null
}

class InsufficientFunds extends Error {
  constructor(public account: string, public needed: number) {
    super(`account ${account} needs ${needed.toFixed(2)} more`)
    this.name = "InsufficientFunds"
  }
}

class Account {
  static #next = 1
  #balance = 0
  readonly number: string
  #frozen = false
  constructor(public owner: string, public currency: Currency = "USD", readonly overdraft = 0) {
    this.number = `AC-${String(Account.#next++).padStart(4, "0")}`
  }
  get balance(): number {
    return Math.round(this.#balance * 100) / 100
  }
  get frozen(): boolean {
    return this.#frozen
  }
  set frozen(v: boolean) {
    this.#frozen = v
  }
  apply(delta: number): void {
    if (this.#frozen) throw new Error(`account ${this.number} is frozen`)
    if (this.#balance + delta < -this.overdraft) throw new InsufficientFunds(this.number, -(this.#balance + delta + this.overdraft))
    this.#balance += delta
  }
  static open(owner: string, deposit: number, currency?: Currency): Account {
    const a = new Account(owner, currency)
    a.apply(deposit)
    return a
  }
}

class Ledger {
  private accounts = new Map<string, Account>()
  private log: Tx[] = []
  private seq = 0
  add(...accts: Account[]): this {
    for (const a of accts) this.accounts.set(a.number, a)
    return this
  }
  get(num: string): Account {
    const a = this.accounts.get(num)
    if (!a) throw new Error(`no account ${num}`)
    return a
  }
  post({ from, to, amount, memo = "", at = "2024-01-01T00:00:00Z" }: TxInput): Tx | null {
    try {
      if (amount <= 0) throw new RangeError("amount must be positive")
      if (from) this.get(from).apply(-amount)
      if (to) this.get(to).apply(amount)
      const tx: Tx = { id: ++this.seq, from: from ?? null, to: to ?? null, amount, memo, at }
      this.log.push(tx)
      return tx
    } catch (e) {
      if (e instanceof InsufficientFunds) {
        console.log(`  rejected: ${e.message} (${e.account})`)
      } else if (e instanceof RangeError) {
        console.log(`  invalid: ${e.message}`)
      } else if (e instanceof Error) {
        console.log(`  error: ${e.message}`)
      }
      return null
    }
  }
  *history(num: string): Generator<Tx> {
    for (const tx of this.log) if (tx.from === num || tx.to === num) yield tx
  }
  statement(num: string, month: string): string[] {
    const a = this.get(num)
    const fmt = new Intl.NumberFormat("en-US", { style: "currency", currency: a.currency })
    const lines: string[] = []
    let running = 0
    for (const tx of this.history(num)) {
      if (!tx.at.startsWith(month)) continue
      const sign = tx.to === num ? 1 : -1
      running += sign * tx.amount
      const d = new Date(tx.at)
      lines.push(`${d.toISOString().slice(0, 10)} ${String(tx.id).padStart(3)} ${fmt.format(sign * tx.amount).padStart(12)} ${tx.memo || "(no memo)"}`)
    }
    lines.push(`net ${fmt.format(running)}`)
    return lines
  }
  audit(): { total: number; byCurrency: Record<string, number>; frozen: string[] } {
    const byCurrency: Record<string, number> = {}
    const frozen: string[] = []
    let total = 0
    for (const [num, a] of this.accounts) {
      byCurrency[a.currency] = (byCurrency[a.currency] ?? 0) + a.balance
      total += a.balance
      if (a.frozen) frozen.push(num)
    }
    return { total: Math.round(total * 100) / 100, byCurrency, frozen }
  }
}

export function main(): void {
  const alice = Account.open("alice", 500)
  const bob = Account.open("bob", 50, "EUR")
  const carol = new Account("carol", "USD", 100)
  const ledger = new Ledger().add(alice, bob, carol)
  const inputs: TxInput[] = [
    { from: alice.number, to: carol.number, amount: 120.5, memo: "rent", at: "2024-03-01T09:00:00Z" },
    { from: carol.number, amount: 200, memo: "cash", at: "2024-03-02T10:30:00Z" },
    { from: carol.number, amount: 50, at: "2024-03-03T11:00:00Z" },
    { to: bob.number, amount: 0.1 + 0.2, memo: "interest", at: "2024-03-31T23:59:59Z" },
    { from: bob.number, to: alice.number, amount: 1000, at: "2024-04-01T00:00:00Z" },
    { from: alice.number, to: "AC-9999", amount: 1, at: "2024-04-02T00:00:00Z" },
    { to: alice.number, amount: -5 },
    { from: alice.number, to: bob.number, amount: 79.99, memo: "gift", at: "2024-04-15T12:00:00Z" },
  ]
  for (const inp of inputs) {
    const tx = ledger.post(inp)
    console.log(tx ? `#${tx.id} ok ${tx.amount}` : "failed", inp.memo ?? "-")
  }
  carol.frozen = true
  ledger.post({ to: carol.number, amount: 10 })
  for (const a of [alice, bob, carol]) {
    console.log(a.number, a.owner.padEnd(6), a.currency, a.balance.toFixed(2), a.frozen ? "frozen" : "")
    for (const month of ["2024-03", "2024-04"]) {
      console.log(` ${month}:`, ledger.statement(a.number, month).join("\n   "))
    }
  }
  const audit = ledger.audit()
  console.log(audit, [...ledger.history(alice.number)].map((t) => t.id))
  const { total, ...rest } = audit
  console.log(total, Object.keys(rest))
}
