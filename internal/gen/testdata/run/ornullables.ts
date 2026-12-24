// a || b of two strings that may be missing: b where a is missing or
// empty, so of b's type, in a chain that ends in a default or not.
interface User {
  readonly name?: string | null
  readonly email?: string | null
}

function who(user: User): string {
  return user.name?.trim() || user.email?.trim() || "Usuario"
}

function maybe(a: string | null, b: string | undefined): string | undefined {
  return a || b
}

export function main(): void {
  console.log(who({ name: " Ana " }), who({ name: "  ", email: "a@b.c" }), who({}))
  console.log(maybe(null, "x"), maybe("y", undefined), maybe("", undefined), maybe(null, ""))
  const n: number | null = null
  const m: number | null = 0
  console.log(n || m)
}
