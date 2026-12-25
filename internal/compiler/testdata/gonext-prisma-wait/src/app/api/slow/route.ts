import { PrismaClient } from "../../../../../prisma-shop/generated/prisma/shop/index"

const prisma = new PrismaClient({ datasourceUrl: process.env.SHOP_DATABASE_URL })

// The module's state: the handler takes the program's lock to write it.
let calls = 0

export async function GET(): Promise<Response> {
  calls++
  const rows = await prisma.$queryRawUnsafe<{ n: number }[]>("SELECT 1 AS n FROM pg_sleep(0.4)")
  return Response.json({ n: rows[0].n, seen: calls > 0 })
}
