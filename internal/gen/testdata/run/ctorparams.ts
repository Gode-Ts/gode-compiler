// ConstructorParameters<typeof C>: the tuple of C's constructor's
// parameters, or of the class it extends.
type Reason = "brand-mismatch" | "unsupported-version"

class BaseError extends Error {
  constructor(message: string, readonly code: string) {
    super(message)
  }
}

class ContractError extends BaseError {
  readonly reason: Reason

  constructor(reason: Reason, description: string, context?: Record<string, unknown>) {
    super(description, "contract." + reason)
    this.reason = reason
  }
}

class StaleError extends ContractError {}

function error(reason: ConstructorParameters<typeof ContractError>[0], description: string, context?: Record<string, unknown>) {
  return new ContractError(reason, description, context)
}

type StaleArgs = ConstructorParameters<typeof StaleError>

function stale(reason: StaleArgs[0], description: StaleArgs[1]): StaleError {
  return new StaleError(reason, description)
}

export function main(): void {
  const e = error("brand-mismatch", "Integration event brand is not allowed.")
  console.log(e.reason, e.code, e.message)
  const s = stale("unsupported-version", "old")
  console.log(s.reason, s.code, s instanceof ContractError)
}
