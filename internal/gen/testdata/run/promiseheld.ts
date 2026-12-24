// Promises held as values: new Promise(executor), await p, Promise.race of
// an async call and a promise that only rejects (a timeout), and the call
// left running, which the program waits for.
async function runWithTimeout(operation: () => Promise<void>, timeoutMs: number): Promise<void> {
  let timeout: NodeJS.Timeout | undefined;
  const timeoutPromise = new Promise<never>((_resolve, reject) => {
    timeout = setTimeout(() => reject(new Error(`timed out after ${timeoutMs}ms`)), timeoutMs);
    timeout.unref();
  });
  try {
    await Promise.race([operation(), timeoutPromise]);
  } finally {
    if (timeout) clearTimeout(timeout);
  }
}

async function fetchValue(ms: number, v: number): Promise<number> {
  await new Promise((r) => setTimeout(r, ms));
  return v;
}

export async function main(): Promise<void> {
  await runWithTimeout(async () => {
    await new Promise((r) => setTimeout(r, 10));
    console.log("fast operation done");
  }, 200);
  try {
    await runWithTimeout(async () => {
      await new Promise((r) => setTimeout(r, 300));
      console.log("slow operation finished later");
    }, 30);
  } catch (error: unknown) {
    console.log("caught:", error instanceof Error ? error.message : "?");
  }
  const ready = new Promise<string>((resolve) => {
    setTimeout(() => resolve("ready"), 20);
  });
  console.log("before await");
  console.log(await ready, await ready);
  const sync = new Promise<number>((resolve) => resolve(7));
  console.log(await sync);
  const thrown = new Promise<number>(() => {
    throw new Error("executor threw");
  });
  try {
    await thrown;
  } catch (error: unknown) {
    console.log("caught:", error instanceof Error ? error.message : "?");
  }
  const first = await Promise.race([fetchValue(40, 1), fetchValue(10, 2)]);
  console.log("race:", first);
}
