// A conditional of a branch of unknown and one of another type (an env's
// normalizer applied, or the input as it is): unknown.
interface Config {
  normalize?: (input: Record<string, unknown>) => Record<string, unknown>;
}

function read(config: Config, input?: unknown): unknown {
  const env = config.normalize
    ? config.normalize((input ?? { HOME: "/root" }) as Record<string, unknown>)
    : input;
  return env;
}

export function main(): void {
  console.log(JSON.stringify(read({}, { a: 1 })), JSON.stringify(read({})));
  console.log(JSON.stringify(read({ normalize: (i) => ({ ...i, normalized: true }) }, { b: 2 })));
  const n: unknown = Math.random() > 2 ? "x" : 5;
  console.log(n);
}
