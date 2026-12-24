// A class's field typed ReturnType<typeof createInbox<Sql>>, whose
// function, of another file, reads consts of its module and passes a
// function of a third as a value: they are declared when it reads them.
import { InboxAdapter } from "./adapter"

export function main(): void {
  const adapter = new InboxAdapter()
  console.log(adapter.claim(["processed", "", "pending"]))
}
