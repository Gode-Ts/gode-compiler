import { describe } from "./errors"

const SETTLED = new Set(["processed", "stale"])
const PREFIX = ["inbox", "v2"].join("/")
const settled = (status: string) => status + "!"

interface Dialect<TSql> {
  readonly sql: (text: string) => TSql
}

export function createInbox<TSql>(dialect: Dialect<TSql>) {
  function resolve(status: string): string {
    if (SETTLED.has(status)) return settled("settled")
    return status
  }

  return {
    claim: (statuses: string[]): string => PREFIX + ": " + statuses.map(describe).map(resolve).join(","),
    query: (id: string): TSql => dialect.sql("select " + id),
  }
}
