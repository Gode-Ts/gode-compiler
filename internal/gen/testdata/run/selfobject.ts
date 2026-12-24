// An object of functions whose methods call each other through the
// object's own name, and a class's static method, of no result type,
// that reads a static field, called by a function declared before it.
interface Scope {
  readonly moduleId: string
  readonly type: string
}

export const Rules = {
  scopeKey(scope: Scope): string {
    return `${scope.moduleId}:${scope.type}`
  },
  closing(scopes: readonly Scope[], partial: readonly Scope[]): readonly Scope[] {
    const keys = new Set(partial.map(Rules.scopeKey))
    return scopes.filter((s) => !keys.has(Rules.scopeKey(s)))
  },
}

export function hashPassword(password: string) {
  return PasswordService.hash(password)
}

export class PasswordService {
  static readonly instance = new PasswordService()

  static hash(password: string) {
    return PasswordService.instance.hash(password)
  }

  hash(password: string) {
    return `h(${password})`
  }
}

const preset = Rules.scopeKey({ moduleId: "p", type: "q" })

export function main(): void {
  console.log(preset)
  const all = [{ moduleId: "a", type: "x" }, { moduleId: "b", type: "y" }]
  console.log(Rules.closing(all, [all[0]]).map(Rules.scopeKey).join(","), hashPassword("pw"))
}
