// Functions read as others of a result of unknown: () => void as a
// listener (...args: unknown[]) => unknown, () => Fields as () => unknown
// (also behind ??), and a block of no return given where a result of
// unknown is read, which gives undefined.
interface Fields {
  version: string;
  sha: string;
}

function fields(): Fields {
  return { version: "1.2.3", sha: "abc" };
}

function listen(event: string, listener: (...args: unknown[]) => unknown): number {
  listener("x", 1);
  return event.length;
}

interface Options {
  releaseInfo?: (() => unknown) | undefined;
}

function info(options: Options): unknown {
  const releaseInfo = options.releaseInfo ?? fields;
  return releaseInfo();
}

export function main(): void {
  let calls = 0;
  const listener = () => {
    calls++;
  };
  console.log(listen("SIGTERM", listener), calls);
  console.log(listen("e", (a, b) => { calls += String(a).length + Number(b); }), calls);
  console.log(JSON.stringify(info({})), JSON.stringify(info({ releaseInfo: () => 7 })));
  const f: () => unknown = fields;
  console.log(JSON.stringify(f()));
}
