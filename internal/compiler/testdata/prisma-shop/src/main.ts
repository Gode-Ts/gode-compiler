import { Prisma, PrismaClient } from "../generated/prisma/shop/index"

const prisma = new PrismaClient({ datasourceUrl: process.env.SHOP_DATABASE_URL })

interface CustomerRow {
  email: string
  name: string | null
  visits: number
  tags: string[]
}

function show(label: string, value: unknown): void {
  console.log(label, JSON.stringify(value))
}

async function reset(): Promise<void> {
  await prisma.$executeRawUnsafe(`TRUNCATE "OrderLine", "Order", "Customer" RESTART IDENTITY CASCADE`)
}

async function seed(): Promise<void> {
  const ana = await prisma.customer.create({
    data: {
      tenantId: "t1",
      email: "ana@example.com",
      name: "Ana",
      tags: ["vip"],
      profile: { city: "Montevideo", langs: ["es", "en"] },
      orders: {
        create: [
          {
            tenantId: "t1",
            total: new Prisma.Decimal("120.50"),
            status: "PAID",
            dueOn: new Date("2026-03-10T00:00:00.000Z"),
            placedAt: new Date("2026-03-01T12:30:00.000Z"),
            lines: { create: [{ sku: "A-1", quantity: 2, price: 10.25 }, { sku: "B-2", quantity: 1, price: 100 }] },
          },
          { tenantId: "t1", total: 15, note: "gift", placedAt: new Date("2026-03-02T08:00:00.000Z") },
        ],
      },
    },
  })
  console.log("created", ana.email, ana.name, ana.tags.join(","), ana.active, ana.visits, ana.score, typeof ana.id, ana.createdAt instanceof Date)
  const many = await prisma.customer.createMany({
    data: [
      { tenantId: "t1", email: "bruno@example.com", name: "Bruno" },
      { tenantId: "t1", email: "carla@example.com" },
      { tenantId: "t2", email: "ana@example.com", name: "Ana T2", visits: 3 },
    ],
  })
  console.log("createMany", many.count)
}

async function reads(): Promise<void> {
  const rows = await prisma.customer.findMany({
    where: { tenantId: "t1" },
    orderBy: { email: "asc" },
    select: { email: true, name: true, visits: true, tags: true },
  })
  show("findMany", rows as CustomerRow[])
  const one = await prisma.customer.findUnique({ where: { tenantId_email: { tenantId: "t2", email: "ana@example.com" } } })
  console.log("findUnique", one?.name, one?.visits)
  const none = await prisma.customer.findUnique({ where: { tenantId_email: { tenantId: "t3", email: "x" } } })
  console.log("findUnique none", none === null)
  const withOrders = await prisma.customer.findFirst({
    where: { email: { startsWith: "ana" }, tenantId: "t1" },
    include: { orders: { orderBy: { number: "asc" }, include: { lines: { orderBy: { sku: "asc" } } } } },
  })
  if (withOrders) {
    for (const o of withOrders.orders) {
      console.log("order", o.number, o.status, o.total.toString(), o.note, o.placedAt.toISOString(), o.dueOn ? o.dueOn.toISOString() : null,
        o.lines.map((l) => `${l.sku}x${l.quantity}@${l.price}`).join(" "))
    }
    show("profile", withOrders.profile)
  }
  const paid = await prisma.customer.findMany({ where: { orders: { some: { status: "PAID" } } }, select: { email: true, tenantId: true } })
  show("some PAID", paid)
  const noOrders = await prisma.customer.findMany({ where: { tenantId: "t1", orders: { none: {} } }, orderBy: { email: "desc" }, select: { email: true } })
  show("none", noOrders)
  const c1 = await prisma.customer.count({ where: { OR: [{ name: null }, { visits: { gte: 3 } }] } })
  const c2 = await prisma.customer.count({ where: { NOT: { tenantId: "t1" } } })
  const c3 = await prisma.customer.count({ where: { email: { contains: "ANA", mode: "insensitive" } } })
  const c4 = await prisma.customer.count({ where: { email: { in: ["bruno@example.com", "carla@example.com"] }, name: { not: null } } })
  console.log("counts", c1, c2, c3, c4)
  const page = await prisma.customer.findMany({ where: { tenantId: "t1" }, orderBy: [{ name: { sort: "asc", nulls: "last" } }], skip: 1, take: 2, select: { email: true } })
  show("page", page)
  const agg = await prisma.orderLine.aggregate({ _sum: { quantity: true, price: true }, _avg: { price: true }, _count: { _all: true }, _min: { sku: true }, _max: { price: true } })
  show("aggregate", agg)
  const groups = await prisma.order.groupBy({ by: ["status"], _count: { _all: true }, _sum: { total: true }, orderBy: { status: "asc" } })
  console.log("groupBy", groups.map((g) => `${g.status}:${g._count._all}:${g._sum.total?.toString()}`).join(" "))
  const raw = await prisma.$queryRaw<{ n: number; tenant: string }[]>`SELECT COUNT(*)::int AS n, "tenantId" AS tenant FROM "Customer" WHERE "tenantId" = ${"t1"} GROUP BY "tenantId"`
  show("queryRaw", raw)
  const cond = Prisma.sql`"visits" >= ${0}`
  const raw2 = await prisma.$queryRaw<{ email: string }[]>(Prisma.sql`SELECT email FROM "Customer" WHERE ${cond} AND "tenantId" IN (${Prisma.join(["t2"])}) ORDER BY email`)
  show("queryRaw sql", raw2)
}

async function writes(): Promise<void> {
  const up = await prisma.customer.update({
    where: { tenantId_email: { tenantId: "t1", email: "bruno@example.com" } },
    data: { visits: { increment: 2 }, tags: { push: "new" }, profile: { plan: "pro" }, score: 4.5 },
  })
  console.log("update", up.visits, up.tags.join(","), JSON.stringify(up.profile), up.score, up.updatedAt >= up.createdAt)
  const um = await prisma.customer.updateMany({ where: { tenantId: "t1", name: null }, data: { name: "Sin nombre" } })
  console.log("updateMany", um.count)
  const u1 = await prisma.customer.upsert({
    where: { tenantId_email: { tenantId: "t2", email: "dora@example.com" } },
    create: { tenantId: "t2", email: "dora@example.com", name: "Dora" },
    update: { visits: { increment: 1 } },
  })
  const u2 = await prisma.customer.upsert({
    where: { tenantId_email: { tenantId: "t2", email: "dora@example.com" } },
    create: { tenantId: "t2", email: "dora@example.com", name: "Dora" },
    update: { visits: { increment: 1 } },
  })
  console.log("upsert", u1.name, u1.visits, u2.visits)
  const bruno = await prisma.customer.findUniqueOrThrow({ where: { tenantId_email: { tenantId: "t1", email: "bruno@example.com" } } })
  const order = await prisma.order.create({
    data: { tenantId: "t1", total: "9.99", customer: { connect: { id: bruno.id } } },
    include: { customer: true },
  })
  console.log("connect", order.number, order.customer.email, order.status, order.total.toNumber())
  const changed = await prisma.order.updateMany({ where: { customerId: bruno.id }, data: { status: "CANCELLED" } })
  console.log("cancelled", changed.count)
}

async function transactions(): Promise<void> {
  const before = await prisma.customer.count()
  try {
    await prisma.$transaction(async (tx) => {
      await tx.customer.create({ data: { tenantId: "t9", email: "tx@example.com" } })
      const inside = await tx.customer.count()
      console.log("inside", inside - before)
      throw new Error("rollback please")
    })
  } catch (e) {
    console.log("tx error", e instanceof Error ? e.message : String(e))
  }
  console.log("after rollback", (await prisma.customer.count()) - before)
  const made = await prisma.$transaction(async (tx) => {
    const c = await tx.customer.create({ data: { tenantId: "t9", email: "ok@example.com" } })
    await tx.customer.update({ where: { id: c.id }, data: { visits: 7 } })
    return tx.customer.findUnique({ where: { id: c.id } })
  })
  console.log("committed", made?.visits, (await prisma.customer.count()) - before)
}

// The array form: the queries run one after another in one transaction.
async function txArrays(): Promise<void> {
  const where = { tenantId: "t1" }
  const [total, rows] = await prisma.$transaction([
    prisma.customer.count({ where }),
    prisma.customer.findMany({ where, orderBy: { email: "asc" }, take: 1 }),
  ])
  console.log("tx array", total, rows.length, rows[0]?.email)
  const counted = await prisma.$transaction([prisma.order.count()] as const)
  console.log("tx array one", counted[0] >= 0)
}

type ShopDatabase = Pick<PrismaClient, "$queryRaw" | "customer">

async function countIn(db: ShopDatabase, tenantId: string): Promise<number> {
  const rows = await db.$queryRaw<{ n: number }[]>(Prisma.sql`SELECT COUNT(*)::int AS n FROM "Customer" WHERE "tenantId" = ${tenantId}`)
  return rows[0]?.n ?? 0
}

async function picked(): Promise<void> {
  const viaRaw = await countIn(prisma, "t1")
  const viaTx = await prisma.$transaction(async (tx) => countIn(tx, "t1"))
  const db: ShopDatabase = prisma
  const viaDelegate = await db.customer.count({ where: { tenantId: "t1" } })
  console.log("picked", viaRaw === viaTx, viaRaw === viaDelegate)
}

async function nullWhere(): Promise<void> {
  const where = { tenantId: "t1", name: null }
  const unnamed = await prisma.customer.count({ where })
  const data = { name: null, visits: 1 }
  const touched = await prisma.customer.updateMany({ where: { tenantId: "t1", email: "carla@example.com" }, data })
  console.log("null where", unnamed, touched.count)
}

async function errors(): Promise<void> {
  try {
    await prisma.customer.create({ data: { tenantId: "t1", email: "ana@example.com" } })
  } catch (e) {
    if (e instanceof Prisma.PrismaClientKnownRequestError) {
      console.log("dup", e.code, JSON.stringify(e.meta))
    }
  }
  try {
    await prisma.customer.update({ where: { id: "missing" }, data: { visits: 1 } })
  } catch (e) {
    if (e instanceof Prisma.PrismaClientKnownRequestError) {
      console.log("missing update", e.code)
    }
  }
  try {
    await prisma.customer.findUniqueOrThrow({ where: { id: "missing" } })
  } catch (e) {
    if (e instanceof Prisma.PrismaClientKnownRequestError) {
      console.log("missing find", e.code)
    }
  }
  try {
    await prisma.customer.delete({ where: { id: "missing" } })
  } catch (e) {
    if (e instanceof Prisma.PrismaClientKnownRequestError) {
      console.log("missing delete", e.code)
    }
  }
}

async function deletes(): Promise<void> {
  const ana = await prisma.customer.findUniqueOrThrow({ where: { tenantId_email: { tenantId: "t1", email: "ana@example.com" } } })
  const gone = await prisma.customer.delete({ where: { id: ana.id } })
  console.log("deleted", gone.email, await prisma.order.count({ where: { customerId: ana.id } }), await prisma.orderLine.count())
  const dm = await prisma.customer.deleteMany({ where: { tenantId: { in: ["t9"] } } })
  console.log("deleteMany", dm.count)
  const n = await prisma.$executeRaw`UPDATE "Customer" SET visits = visits + 1 WHERE "tenantId" = ${"t2"}`
  console.log("executeRaw", n)
}

export async function main(): Promise<void> {
  await reset()
  await seed()
  await reads()
  await writes()
  await transactions()
  await txArrays()
  await picked()
  await nullWhere()
  await errors()
  await deletes()
  await prisma.$disconnect()
}
