import type { TransactionalOptions } from "./interfaces";

// ── Active-transaction context (concurrency-safe) ────────────────────────────
// The active Prisma transaction client lives in AsyncLocalStorage, scoped to
// the async execution context of a single @Transactional call — NOT on the
// repository instance. This is what makes the decorator safe on shared
// singleton repositories: concurrent calls each run in their own async context
// with their own `tx`, so they can never clobber each other's transaction.
type TransactionStorage = {
  getStore(): Record<string, unknown> | undefined;
  run<T>(store: Record<string, unknown>, callback: () => T): T;
};

let transactionStorage: TransactionStorage | null = null;
let transactionStorageInitPromise: Promise<TransactionStorage> | null = null;

async function ensureTransactionStorage(): Promise<TransactionStorage> {
  if (transactionStorage) {
    return transactionStorage;
  }

  if (!transactionStorageInitPromise) {
    transactionStorageInitPromise = import("node:async_hooks").then(
      ({ AsyncLocalStorage }) =>
        new AsyncLocalStorage<Record<string, unknown>>(),
    );
  }

  transactionStorage = await transactionStorageInitPromise;
  return transactionStorage;
}

// Stash for the real PrismaClient, set once when the ALS-aware proxy replaces
// `this.prisma`. Keyed by a registered symbol so repeated installs are no-ops.
const realClientKey = Symbol.for(
  "@zentra-os/decorators/transactional-real-client",
);

// ── Metadata storage (WeakMap keyed by method function) ──────────────────────
// We key by the METHOD FUNCTION (not the prototype) because esbuild/tsx
// transpiles using the new TC39 decorator spec, where the decorator receives
// (methodFn, context) and does NOT receive the prototype.
const transactionalMethodsMap = new WeakMap<
  (...args: unknown[]) => unknown,
  Set<string>
>();

function markTransactionalMethod(
  methodFn: (...args: unknown[]) => unknown,
  propertyKey: string | symbol,
): void {
  let set = transactionalMethodsMap.get(methodFn);
  if (!set) {
    set = new Set<string>();
    transactionalMethodsMap.set(methodFn, set);
  }
  set.add(String(propertyKey));
}

/**
 * Returns the set of method names decorated with `@Transactional` on a given
 * prototype or class. Iterates own function properties and looks each up in the
 * internal WeakMap. Used by doctor rules.
 */
export function getTransactionalMethods(target: object): ReadonlySet<string> {
  const result = new Set<string>();
  const proto = target as Record<string | symbol, unknown>;

  for (const key of Object.getOwnPropertyNames(proto)) {
    const value = proto[key];
    if (typeof value === "function") {
      const names = transactionalMethodsMap.get(
        value as (...args: unknown[]) => unknown,
      );
      if (names) {
        for (const name of names) {
          result.add(name);
        }
      }
    }
  }

  return result;
}

// ── Proxies ──────────────────────────────────────────────────────────────────

/**
 * Creates a Proxy that delegates model-like properties to a concrete
 * transaction client `tx`, while keeping infrastructure methods (`$transaction`,
 * `$connect`, `$on`, ...) on the original client. Exposed as a utility; the
 * decorator itself uses the AsyncLocalStorage-aware variant below.
 */
export function createTransactionProxy<TClient extends Record<string, unknown>>(
  _originalClient: TClient,
  tx: Record<string, unknown>,
): TClient {
  return new Proxy(_originalClient, {
    get(target, prop: string | symbol): unknown {
      const key = prop as string;
      if (typeof key === "string" && !key.startsWith("$") && key in tx) {
        return tx[key];
      }

      return (target as Record<string, unknown>)[prop as string];
    },
  }) as unknown as TClient;
}

/**
 * Installs (once per instance) a stable proxy as `this.prisma`. On each model
 * access the proxy consults AsyncLocalStorage: if a transaction is active in
 * the current async context it delegates to that `tx`, otherwise to the real
 * client. Infrastructure (`$`-prefixed) members always hit the real client.
 *
 * Because the proxy is installed once and the per-call `tx` lives in ALS, there
 * is no per-call mutation of instance state — safe under concurrency.
 *
 * @returns the real (unwrapped) PrismaClient.
 */
function ensureTransactionalPrisma(
  self: Record<string, unknown>,
): Record<string, unknown> {
  const stashed = (self as unknown as Record<symbol, unknown>)[realClientKey] as
    | Record<string, unknown>
    | undefined;
  if (stashed) {
    return stashed;
  }

  const real = self.prisma as Record<string, unknown>;

  Object.defineProperty(self, realClientKey, {
    configurable: false,
    enumerable: false,
    value: real,
    writable: false,
  });

  const proxy = new Proxy(real, {
    get(target, prop: string | symbol): unknown {
      const key = prop as string;
      if (typeof key === "string" && !key.startsWith("$")) {
        const tx = transactionStorage?.getStore();
        if (tx && key in tx) {
          return tx[key];
        }
      }

      return (target as Record<string, unknown>)[prop as string];
    },
  });

  self.prisma = proxy;
  return real;
}

// ── Decorator ─────────────────────────────────────────────────────────────────

/**
 * Marks a repository method as transactional.
 *
 * Runs the method body inside `prisma.$transaction(async (tx) => { ... })`. The
 * active `tx` is published to AsyncLocalStorage, and `this.prisma` is a stable
 * proxy that routes model access to the active `tx` (infrastructure calls go to
 * the real client). The context unwinds automatically, including on error
 * (which rolls back).
 *
 * **Concurrency-safe**: the transaction lives in async context, not on the
 * (potentially singleton) repository instance.
 *
 * **Restrictions:**
 * - Only methods returning `Promise<T>`.
 * - The class must have a `prisma` property exposing `$transaction`.
 * - Not compatible with `$transaction([...])` array/batch style.
 *
 * Supports both legacy experimental decorators and the new TC39 decorator spec
 * (used by `tsx`/esbuild).
 *
 * @example
 * ```ts
 * @ZentraRepository("ticket.ticket.repository")
 * export class TicketRepositoryAdapter {
 *   constructor(private readonly prisma: PrismaClient) {}
 *
 *   @Transactional({ timeout: 30_000 })
 *   async createTicket(mutation: TicketDraftMutation): Promise<TicketRecord> {
 *     const record = await this.prisma.ticket.create({ ... });
 *     return toTicketRecord(record);
 *   }
 * }
 * ```
 */
export function Transactional(options?: TransactionalOptions): MethodDecorator {
  return function transactionalDecorator(
    // Legacy experimental: (target, propertyKey, descriptor)
    // esbuild/tsx (new spec):  (methodFn, context)
    first: object | ((...args: unknown[]) => Promise<unknown>),
    second: string | symbol | DecoratorContext,
    third?: PropertyDescriptor,
  ): undefined | ((...args: unknown[]) => Promise<unknown>) {
    const isNewSpec =
      third === undefined &&
      second !== null &&
      typeof second === "object" &&
      "kind" in second;

    const methodName: string | symbol = isNewSpec
      ? (second as DecoratorContext).name
      : (second as string | symbol);

    const originalMethod = (
      isNewSpec ? first : (third as PropertyDescriptor).value
    ) as (...args: unknown[]) => Promise<unknown>;

    if (typeof originalMethod !== "function") {
      throw new TypeError(
        `@Transactional can only be applied to methods, ` +
          `but "${String(methodName)}" is not a function`,
      );
    }

    const wrapper = async function (
      this: Record<string, unknown>,
      ...args: unknown[]
    ): Promise<unknown> {
      const currentPrisma = this.prisma as
        | { $transaction?: unknown }
        | undefined;

      if (!currentPrisma || typeof currentPrisma.$transaction !== "function") {
        throw new Error(
          `@Transactional on "${String(methodName)}" requires ` +
            `'this.prisma' with a $transaction method`,
        );
      }

      const real = ensureTransactionalPrisma(this);
      const storage = await ensureTransactionStorage();

      const transactionFn = real.$transaction as (
        fn: (tx: unknown) => Promise<unknown>,
        opts?: { maxWait?: number; timeout?: number },
      ) => Promise<unknown>;
      const runTransaction = transactionFn.bind(real) as (
        fn: (tx: unknown) => Promise<unknown>,
        opts?: { maxWait?: number; timeout?: number },
      ) => Promise<unknown>;

      const txOptions = options as
        | { maxWait?: number; timeout?: number }
        | undefined;

      return runTransaction(
        (tx: unknown) =>
          storage.run(tx as Record<string, unknown>, () =>
            originalMethod.apply(this, args),
          ),
        txOptions,
      );
    };

    markTransactionalMethod(wrapper, methodName);

    if (isNewSpec) {
      // New TC39 spec: returning the wrapper replaces the method.
      return wrapper;
    }

    // Legacy experimental spec: mutate descriptor.value in place.
    (third as PropertyDescriptor).value = wrapper;
  } as unknown as MethodDecorator;
}

/** Minimal context shape for the new TC39 decorator spec. */
interface DecoratorContext {
  kind: string;
  name: string | symbol;
  access?: object;
  private?: boolean;
  static?: boolean;
  addInitializer?(fn: () => void): void;
}
