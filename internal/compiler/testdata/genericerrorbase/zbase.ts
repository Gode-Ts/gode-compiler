export class BaseError extends Error {
  readonly code: string;
  constructor(message: string, code: string) {
    super(message);
    this.name = "BaseError";
    this.code = code;
  }
}
