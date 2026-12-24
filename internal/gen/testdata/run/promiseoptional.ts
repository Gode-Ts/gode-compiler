// return new Promise(...) of a function of Promise<T>, and an async arrow
// of f?.(x) ?? Promise.resolve().
interface Options {
  cleanup?: (input: { n: number }) => Promise<void> | void;
}

function later(value: string, ms: number): Promise<string> {
  return new Promise((resolve) => {
    setTimeout(() => resolve(value), ms);
  });
}

async function runCleanup(options: Options): Promise<void> {
  const run: () => Promise<void> = () => options.cleanup?.({ n: 3 }) ?? Promise.resolve();
  await run();
}

let counter = 0;

export async function main(): Promise<void> {
  console.log(await later("hello", 10));
  await runCleanup({});
  await runCleanup({
    cleanup: async ({ n }) => {
      counter += n;
      console.log("cleanup ran", counter);
    },
  });
  console.log("end", counter);
}
