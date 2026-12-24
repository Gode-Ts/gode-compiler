import { createInbox } from "./inbox"

class Sql {
  constructor(readonly text: string) {}
}

export class InboxAdapter {
  private readonly inbox: ReturnType<typeof createInbox<Sql>>

  constructor() {
    this.inbox = createInbox({ sql: (text: string) => new Sql(text) })
  }

  claim(statuses: string[]): string {
    return this.inbox.claim(statuses) + " | " + this.inbox.query("e1").text
  }
}
