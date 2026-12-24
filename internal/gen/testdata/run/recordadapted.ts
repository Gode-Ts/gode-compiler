interface ConsumerPort {
  consume(event: string): string;
}

class Consumer<T = unknown> {
  constructor(private readonly brand: string, private readonly tag?: T) {}
  consume(event: string): string {
    return `${this.brand} took ${event}`;
  }
}

class Relay {
  constructor(private readonly consumers: Record<string, ConsumerPort>) {}
  run(event: string): string[] {
    return Object.keys(this.consumers)
      .sort()
      .map((k) => `${k}: ${this.consumers[k]!.consume(event)}`);
  }
}

export function main(): void {
  const consumers = {
    apex: new Consumer("apex"),
    movitaxi: new Consumer("movitaxi"),
  } as const;
  const relay = new Relay(consumers);
  console.log(relay.run("ride.created").join("\n"));
  const direct = new Relay({ solo: new Consumer<number>("solo", 1) });
  console.log(direct.run("x").join("\n"));
}
