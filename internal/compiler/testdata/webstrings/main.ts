export async function main(): Promise<void> {
  const form = new FormData()
  form.append("note", "hola")
  form.append("photo", new File(["x"], "a.png"))
  console.log(String(form.get("note") ?? ""), String(form.get("photo")), String(form.get("none")))
  console.log("saved " + (form.get("note") ?? ""), "file " + form.get("photo"), `t ${form.get("photo")} ${form.get("note")}`)
}

class Money {
  constructor(readonly cents: number) {}
  toString(): string {
    return (this.cents / 100).toFixed(2) + " UYU"
  }
}

class Plain {
  constructor(readonly n: number) {}
}

const values: unknown[] = [new Money(1250), new Plain(1), "x", 2]
console.log(values.map((v) => String(v)).join(" | "), `${new Money(5)}`, new Blob(["a"]).toString())
