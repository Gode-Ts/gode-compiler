import { PrismaClient } from "../generated/prisma/shop/index"

type ExtendablePrismaClient = {
  $extends(...args: unknown[]): unknown
}

interface QueryParams {
  model?: string
  operation: string
  args: Record<string, unknown>
  query: (args: Record<string, unknown>) => unknown
}

const READS = new Set(["findMany", "findFirst", "count"])
const seen: string[] = []

function scoped<TClient extends ExtendablePrismaClient>(prisma: TClient, tenantId: string): TClient {
  return prisma.$extends({
    query: {
      $allModels: {
        $allOperations({ model, operation, args, query }: QueryParams) {
          seen.push(`scoped ${model}.${operation}`)
          if (READS.has(operation)) {
            args.where = { ...(args.where as object | undefined), tenantId }
          } else if (operation === "create") {
            args.data = { ...(args.data as object | undefined), tenantId }
          }
          return query(args)
        },
      },
    },
  }) as TClient
}

function safetyNet<TClient extends ExtendablePrismaClient>(prisma: TClient, models: string[]): TClient {
  const aware = new Set(models)
  return prisma.$extends({
    query: {
      $allModels: {
        $allOperations({ model, operation, args, query }: QueryParams) {
          seen.push(`net ${model}.${operation}`)
          const where = args.where as Record<string, unknown> | undefined
          if (model && aware.has(model) && READS.has(operation) && where?.tenantId === undefined) {
            throw new Error(`Missing tenantId in ${model}.${operation}`)
          }
          return query(args)
        },
      },
    },
  }) as TClient
}

export async function main(): Promise<void> {
  const base = new PrismaClient({ datasourceUrl: process.env.SHOP_DATABASE_URL })
  await base.$executeRawUnsafe(`TRUNCATE "OrderLine", "Order", "Customer" RESTART IDENTITY CASCADE`)
  await base.customer.create({ data: { tenantId: "t2", email: "otro@example.com", name: "Otro" } })

  const t1 = scoped(base, "t1")
  const ana = await t1.customer.create({ data: { email: "ana@example.com", name: "Ana" } })
  console.log("created", ana.tenantId, ana.email)
  await t1.customer.create({ data: { email: "beto@example.com", name: "Beto" } })

  const rows = await t1.customer.findMany({ orderBy: { email: "asc" }, select: { email: true, tenantId: true } })
  console.log("t1 rows", JSON.stringify(rows))
  console.log("t1 count", await t1.customer.count())
  console.log("all count", await base.customer.count())

  const guarded = safetyNet(t1, ["Customer"])
  console.log("guarded count", await guarded.customer.count())
  const net = safetyNet(base, ["Customer"])
  try {
    await net.customer.findMany({})
    console.log("no error")
  } catch (e) {
    console.log("refused", e instanceof Error ? e.message : String(e))
  }

  const inTx = await t1.$transaction(async (tx) => {
    await tx.customer.create({ data: { email: "caro@example.com", name: "Caro" } })
    return tx.customer.count()
  })
  console.log("in tx", inTx)
  console.log(seen.join("\n"))
  await base.$disconnect()
}
