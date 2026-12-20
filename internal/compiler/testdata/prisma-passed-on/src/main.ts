import { type PrismaClient as AliasClient, clientLabel } from "./alias"
import { type PrismaClient } from "./again"
import { describeClient } from "./uow"

class Repo {
  constructor(private readonly prisma?: PrismaClient) {}
  name(): string {
    return describeClient(this.prisma ?? null)
  }
}

function label(client?: AliasClient): string {
  return clientLabel(client)
}

export function main(): void {
  console.log(new Repo().name(), label())
}
