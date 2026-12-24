// process.on, once, removeListener, listenerCount and emit, of an event
// and of signals, and process.stdout.write and process.stderr.write.
export function main(): void {
  const seen: string[] = [];
  const onA = (...args: unknown[]) => {
    seen.push("a:" + String(args[0]));
  };
  const onceB = () => {
    seen.push("b");
  };
  process.on("job:tick", onA);
  process.once("job:tick", onceB);
  console.log(process.listenerCount("job:tick"));
  console.log(process.emit("job:tick", 1), process.emit("job:tick", 2), process.emit("none"));
  process.removeListener("job:tick", onA);
  console.log(process.listenerCount("job:tick"), process.emit("job:tick", 3));
  console.log(seen.join(","));
  process.stdout.write(`${JSON.stringify({ ok: true, n: seen.length })}\n`);
  process.stderr.write("to stderr\n");
  const listeners = ["SIGTERM", "SIGINT"].map((signalName) => {
    const listener = () => {
      seen.push(signalName);
    };
    process.once(signalName, listener);
    return { listener, signalName };
  });
  console.log(process.listenerCount("SIGTERM"), process.listenerCount("SIGINT"));
  for (const { listener, signalName } of listeners) {
    process.removeListener(signalName, listener);
  }
  console.log(process.listenerCount("SIGTERM"), process.listenerCount("SIGINT"));
}
