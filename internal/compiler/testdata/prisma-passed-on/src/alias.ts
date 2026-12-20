// An alias of the client's type by its own name.
export type PrismaClient =
  import("../generated/prisma/shop/index").PrismaClient

export function clientLabel(client: PrismaClient | undefined): string {
  return client === undefined ? "unset" : "set"
}
