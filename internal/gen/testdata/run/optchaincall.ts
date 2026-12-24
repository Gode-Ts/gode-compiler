// a?.b?.(x): the call made when each part read with ?. is there, as
// context.logger?.info?.(...) of a logger that may not be given.
interface Logger {
  info?: (obj: Record<string, unknown>, msg: string) => void;
  error?: (obj: Record<string, unknown>, msg: string) => void;
}

interface Ctx {
  logger?: Logger;
  name: string;
}

function log(ctx: Ctx, msg: string): void {
  ctx.logger?.info?.({ name: ctx.name }, msg);
  ctx.logger?.error?.({ name: ctx.name, level: 50 }, msg);
}

class Box {
  ctx?: Ctx;
  run(msg: string): void {
    this.ctx?.logger?.info?.({ via: "box" }, msg);
  }
}

export function main(): void {
  const lines: string[] = [];
  const full: Logger = {
    info: (obj, msg) => {
      lines.push("info " + JSON.stringify(obj) + " " + msg);
    },
    error: (obj, msg) => {
      lines.push("error " + JSON.stringify(obj) + " " + msg);
    },
  };
  log({ name: "none" }, "a");
  log({ name: "empty", logger: {} }, "b");
  log({ name: "full", logger: full }, "c");
  log({ name: "info", logger: { info: full.info } }, "d");
  const b = new Box();
  b.run("e");
  b.ctx = { name: "x", logger: full };
  b.run("f");
  b.ctx?.logger?.info?.({}, "g");
  console.log(lines.length);
  for (const l of lines) console.log(l);
}
