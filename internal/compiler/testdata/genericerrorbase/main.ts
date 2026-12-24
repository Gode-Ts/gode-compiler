// A class extending an instance of a generic class whose class extends
// one of a file the checker reads later, that extends Error: an Error
// still, with its name and message.
import { Holder } from "./holder.ts";

class NumberHolder extends Holder<number> {
  twice(n: number): number {
    return this.wrap(n)[0] * 2;
  }
}

export function main(): void {
  const h = new NumberHolder("boom", "E7");
  console.log(h.name, h.message, h.code, h.twice(21), h instanceof Error);
}
