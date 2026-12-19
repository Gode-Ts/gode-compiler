// Typed provider tokens, as Zentra writes them.
export interface ZentraTypedProviderToken<_T = unknown> {
  readonly __brand: "ZentraProviderToken"
  readonly __token: symbol
  readonly id: string
}

export function createProviderToken<T>(id: string): ZentraTypedProviderToken<T> {
  return { __brand: "ZentraProviderToken" as const, __token: Symbol.for(`@zentra-os/di/${id}`), id }
}

export function isTypedProviderToken(value: unknown): value is ZentraTypedProviderToken {
  return typeof value === "object" && value !== null && "__brand" in value && (value as ZentraTypedProviderToken).__brand === "ZentraProviderToken"
}

export function normalizeTokenKey(token: unknown): string | symbol | (abstract new (...args: unknown[]) => unknown) {
  if (isTypedProviderToken(token)) {
    return token.__token
  }
  return token as string | symbol | (abstract new (...args: unknown[]) => unknown)
}
