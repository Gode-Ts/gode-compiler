import { ResultAsync } from "neverthrow"
import { PrismaClient } from "../../../../../prisma-shop/generated/prisma/shop/index"

const prisma = new PrismaClient({ datasourceUrl: process.env.SHOP_DATABASE_URL })

let calls = 0

async function slow(): Promise<number> {
  const rows = await prisma.$queryRawUnsafe<{ n: number }[]>("SELECT 2 AS n FROM pg_sleep(0.4)")
  return rows[0].n
}

// A handler that is not async, which gives a ResultAsync, as Zentra's do:
// in Go its call of slow has no context of its own.
function handle(): ResultAsync<number, Error> {
  return ResultAsync.fromPromise(slow(), (e) => (e instanceof Error ? e : new Error(String(e))))
}

export async function GET(): Promise<Response> {
  calls++
  const result = await handle()
  return Response.json({ n: result.isOk() ? result.value : -1, seen: calls > 0 })
}
