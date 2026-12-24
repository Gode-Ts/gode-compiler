interface UnitOfWorkPort<TTransaction = unknown> {
  run<TValue>(work: (transaction: TTransaction) => TValue): TValue;
}

class Tx {
  constructor(readonly name: string) {}
  query(sql: string): string {
    return `${this.name}: ${sql}`;
  }
}

class TxUnitOfWork<TTransaction = Tx> implements UnitOfWorkPort<TTransaction> {
  constructor(private readonly open: () => TTransaction) {}
  run<TValue>(work: (transaction: TTransaction) => TValue): TValue {
    return work(this.open());
  }
}

interface ConsumerDeps<TTransaction> {
  readonly brandId: string;
  readonly unitOfWork: UnitOfWorkPort<TTransaction>;
}

class Consumer<TTransaction = unknown> {
  constructor(private readonly deps: ConsumerDeps<TTransaction>) {}
  consume(event: string, read: (tx: TTransaction) => string): string {
    return this.deps.unitOfWork.run((tx) => `${this.deps.brandId} ${event} ${read(tx)}`);
  }
}

export function main(): void {
  const unitOfWork = new TxUnitOfWork<Tx>(() => new Tx("tx1"));
  const consumers = {
    apex: new Consumer({ brandId: "apex", unitOfWork }),
    movitaxi: new Consumer({ brandId: "movitaxi", unitOfWork }),
  } as const;
  for (const c of [consumers.apex, consumers.movitaxi]) {
    console.log(c.consume("ride.created", (tx) => tx.query("select 1")));
  }
}
