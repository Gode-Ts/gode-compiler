// NodeJS.Timeout and NodeJS.Signals, and a timer's unref(), ref() and
// hasRef(): one unref'd does not keep the program running.
const signals: readonly NodeJS.Signals[] = ["SIGTERM", "SIGINT"];

async function runWithTimeout(operation: () => Promise<string>, timeoutMs: number): Promise<string> {
  let timeout: NodeJS.Timeout | undefined;
  timeout = setTimeout(() => {
    console.log("never: unref'd and cleared");
  }, timeoutMs);
  timeout.unref();
  console.log("hasRef", timeout.hasRef());
  try {
    return await operation();
  } finally {
    if (timeout) clearTimeout(timeout);
  }
}

export async function main(): Promise<void> {
  console.log(signals.join(","));
  const r = await runWithTimeout(async () => "done", 10_000);
  console.log(r);
  // A timer that is unref'd does not keep the program running.
  const t = setTimeout(() => console.log("not printed"), 60_000);
  t.unref();
  const u = setTimeout(() => console.log("printed: ref'd again"), 20);
  u.unref();
  u.ref();
  console.log("end of main", u.hasRef());
}
