// typeof x.p === "number" (and "string") of an optional or nullable
// property, and typeof v of a number | undefined, narrow them to the
// primitive where it holds.
type Claims = { readonly exp: number; readonly iat?: number };

function late(c: Claims, now: number): boolean {
  return typeof c.iat === "number" && c.iat > now;
}

export function main(): void {
  main2();
  console.log(late({ exp: 1, iat: 5 }, 3), late({ exp: 1 }, 3), late({ exp: 1, iat: 2 }, 3));
}

function label(c: { name?: string; n: number | null }, v: number | undefined): string {
  let out = "";
  if (typeof c.name === "string") out += c.name.toUpperCase();
  if (typeof c.n === "number") out += c.n + 1;
  if (typeof v === "number") out += v * 2;
  return out;
}

export function main2(): void {
  console.log(label({ name: "ana", n: 2 }, 4), label({ n: null }, undefined));
}
