import { ok, type Result } from "neverthrow"

// A resolver of a union of a context, a failure or a Result of the
// context, passed where a generic one of the same union is read.
type Fail = { ok: false; message: string }
type DiscriminatedOk<T extends object> = T & { ok: true }
type AnyContext<T extends object> = DiscriminatedOk<T> | Fail | Result<T, Error>
type Resolver<T extends object> = (input: string) => Promise<AnyContext<T>>

type TenantContext = { ok: true; tenantId: string } | { ok: false; message: string }
type OkContext = Extract<TenantContext, { ok: true }>

async function resolveTenant(input: string): Promise<TenantContext> {
  return input === "" ? { ok: false, message: "falta el tenant" } : { ok: true, tenantId: input }
}

async function resolveAction(input: string): Promise<TenantContext | Result<OkContext, Error>> {
  if (input === "r") return ok({ ok: true, tenantId: "from-result" })
  return resolveTenant(input)
}

function create<T extends object>(options: { readonly resolve: Resolver<T> }): (input: string) => Promise<string> {
  return async (input) => {
    const raw = await options.resolve(input)
    if ("isOk" in raw) return raw.isOk() ? "result ok" : "result err"
    return raw.ok ? "ok" : `fail ${raw.message}`
  }
}

export async function main(): Promise<void> {
  const action = create<OkContext>({ resolve: resolveAction })
  console.log(await action("t1"), await action(""), await action("r"))
}
