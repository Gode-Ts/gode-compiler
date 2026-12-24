// gode's transactional.ts of @zentra-os/decorators. Zentra's
// @Transactional replaces the method, as the program runs, by one that
// runs it in this.prisma.$transaction, and routes this.prisma's models
// to the transaction with a Proxy and AsyncLocalStorage. gode writes such
// a method as that when it compiles the class (see zentraTransactional),
// so the decorator is not called.
import type { TransactionalOptions } from "./interfaces"

export function Transactional(_options?: TransactionalOptions): (target: object, propertyKey: string | symbol) => void {
  return (_target: object, _propertyKey: string | symbol): void => {}
}

// getTransactionalMethods reads, in Zentra, the methods its decorator
// marked as the program ran; gode's marks none.
export function getTransactionalMethods(_target: object): ReadonlySet<string> {
  return new Set<string>()
}
