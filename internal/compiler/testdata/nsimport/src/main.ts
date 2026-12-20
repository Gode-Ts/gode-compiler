import * as Prisma from "./client/ns"
import { PrismaClient, Role } from "./client/index"

function run(tx: Prisma.TransactionClient, where: Prisma.UserWhereInput): string {
  return `${tx.hello()} ${String(where.email)}`
}

export function main(): void {
  const q = Prisma.sql`SELECT ${1} + ${2}`
  console.log(q.strings.join("?"), q.values.length)
  const where: Prisma.UserWhereInput = {}
  where.email = "a@b"
  console.log(run(new PrismaClient(), where))
  const r: Role = Role.ADMIN
  const s: Role = "USER"
  console.log(r, s)
  try {
    throw new Prisma.PrismaClientKnownRequestError("dup", { code: "P2002" })
  } catch (e) {
    if (e instanceof Prisma.PrismaClientKnownRequestError) console.log(e.code, e.message)
  }
}
