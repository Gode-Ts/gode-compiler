// A listener of no result added where one of unknown is read, and taken
// out by the same function: its adapter is made once.
type Listener = (...args: unknown[]) => unknown;

const listeners: Listener[] = [];

function on(listener: Listener): void {
  listeners.push(listener);
}

function off(listener: Listener): void {
  const i = listeners.indexOf(listener);
  if (i >= 0) listeners.splice(i, 1);
}

export function main(): void {
  let hits = 0;
  const made: Array<() => void> = [];
  for (const name of ["SIGTERM", "SIGINT"]) {
    const listener = () => {
      hits += name.length;
    };
    made.push(listener);
    on(listener);
  }
  for (const l of listeners) l();
  off(made[0]);
  console.log(listeners.length, hits);
  for (const l of listeners) l();
  off(made[1]);
  console.log(listeners.length, hits);
}
