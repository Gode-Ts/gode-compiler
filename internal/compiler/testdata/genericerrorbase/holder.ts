import { BaseError } from "./zbase.ts";

export class Holder<T> extends BaseError {
  wrap(v: T): T[] {
    return [v];
  }
}
