// The part of Zentra's @zentra-os/runtime-errors that gode's
// @zentra-os/decorators/validation reads.
export class ZentraPackageError extends Error {
  constructor(description: string) {
    super(description)
    this.name = "ZentraPackageError"
  }
}
