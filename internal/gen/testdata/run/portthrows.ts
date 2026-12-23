// A class whose async methods throw, passed as a port of ResultAsync methods.
import { ResultAsync, errAsync, okAsync } from "neverthrow";

export interface PurgeTenantDataInput {
  readonly tenantId: string;
}

export interface RepositoryPort {
  deleteTenantData(input: PurgeTenantDataInput): ResultAsync<void, Error>;
  count(input: PurgeTenantDataInput): ResultAsync<number, Error>;
}

function client(tenant: string): { deleted: string } {
  if (tenant === "boom") {
    throw new Error("no client")
  }
  return { deleted: tenant }
}

class Repository implements RepositoryPort {
  deleteTenantData(input: { tenantId: string }): ResultAsync<void, Error> {
    if (input.tenantId === "") {
      return errAsync(new Error("empty"))
    }
    const c = client(input.tenantId)
    console.log("deleted", c.deleted)
    return okAsync(undefined)
  }
  count(input: { tenantId: string }): ResultAsync<number, Error> {
    return okAsync(input.tenantId.length)
  }
}

async function purge(repo: RepositoryPort, tenantId: string): Promise<string> {
  try {
    const r = await repo.deleteTenantData({ tenantId })
    const n = await repo.count({ tenantId })
    return r.isOk() ? `ok ${n.isOk() ? n.value : -1}` : `err ${r.error.message}`
  } catch (e) {
    return `caught ${(e as Error).message}`
  }
}

export async function main(): Promise<void> {
  const repo: RepositoryPort = new Repository()
  console.log(await purge(repo, "t1"))
  console.log(await purge(repo, ""))
  console.log(await purge(repo, "boom"))
}
