import { err, errAsync, ok, okAsync, type Result, type ResultAsync } from "neverthrow"

// Two records of the same fields, of two modules: a function returning
// one passes where a port's function returns the other.
interface InvitationRecord {
  readonly tenantId: string
  readonly userId: string
}

interface PortInvitationRecord {
  readonly tenantId: string
  readonly userId: string
}

interface MembershipPort {
  findInvitation(input: { readonly token: string }): ResultAsync<PortInvitationRecord, Error>
  count(input: { readonly token: string }): ResultAsync<number, Error>
}

function findInvitationInTransaction(input: { readonly token: string }): ResultAsync<InvitationRecord, Error> {
  if (input.token === "") {
    return errAsync(new Error("missing token"))
  }
  return okAsync({ tenantId: "t-" + input.token, userId: "u1" })
}

const port = (): MembershipPort => ({
  findInvitation: findInvitationInTransaction,
  count: (input) => okAsync(input.token.length),
})

export async function main(): Promise<void> {
  const p = port()
  for (const token of ["abc", ""]) {
    const r = await p.findInvitation({ token })
    console.log(r.isOk() ? r.value.tenantId + "/" + r.value.userId : "error: " + r.error.message)
  }
  console.log((await p.count({ token: "abcd" }))._unsafeUnwrap())
  await rows()
}


interface Row {
  readonly id: string
  readonly total: number
}

interface PortRow {
  readonly id: string
  readonly total: number
}

interface Port {
  load(id: string): ResultAsync<PortRow, Error>
  check(id: string): Result<PortRow, Error>
  fetchRow(id: string): Promise<PortRow>
}

function loadRow(id: string): ResultAsync<Row, Error> {
  return okAsync({ id, total: id.length * 10 })
}

function checkRow(id: string): Result<Row, Error> {
  return id === "" ? err(new Error("empty")) : ok({ id, total: 1 })
}

async function fetchRow(id: string): Promise<Row> {
  return { id: id + "!", total: 7 }
}

const rowPort: Port = { load: loadRow, check: checkRow, fetchRow }

async function rows(): Promise<void> {
  const direct: ResultAsync<PortRow, Error> = loadRow("abc")
  const r = await direct
  console.log(r.isOk() ? JSON.stringify(r.value) : r.error.message)
  console.log(JSON.stringify((await rowPort.load("xy"))._unsafeUnwrap()))
  const c = rowPort.check("")
  console.log(c.isErr() ? c.error.message : "ok")
  console.log(JSON.stringify(rowPort.check("z")._unsafeUnwrap()))
  console.log(JSON.stringify(await rowPort.fetchRow("q")))
}
