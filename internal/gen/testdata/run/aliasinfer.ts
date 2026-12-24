// A generic function of a dialect's SQL type, whose result is an object
// of methods returning it, called from another generic function.
interface Dialect<TSql> {
  readonly sql: (text: string) => TSql
  readonly empty: TSql
}

interface Database<TSql> {
  run(query: TSql): string
}

type BuilderDialect<TSql> = Dialect<TSql>

function createBuilder<TSql>(dialect: BuilderDialect<TSql>) {
  const col = (name: string): TSql => dialect.sql('"' + name + '"')
  return {
    countQuery(table: string): TSql {
      return col("count:" + table)
    },
    emptyQuery(): TSql {
      return dialect.empty
    },
  }
}

interface ReaderOptions<TSql> {
  readonly database: Database<TSql>
  readonly dialect: BuilderDialect<TSql>
}

export function createReader<TSql>(options: ReaderOptions<TSql>): { count: (table: string) => string; empty: () => string } {
  const build = createBuilder(options.dialect)
  const { database } = options
  return {
    count: (table: string): string => database.run(build.countQuery(table)),
    empty: (): string => database.run(build.emptyQuery()),
  }
}

class Sql {
  constructor(readonly text: string) {}
}

export function main(): void {
  const reader = createReader<Sql>({
    database: { run: (query) => "ran " + query.text },
    dialect: { sql: (text) => new Sql(text), empty: new Sql("") },
  })
  console.log(reader.count("users"))
  console.log(reader.empty())
}
