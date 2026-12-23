import { err, ok, type Result } from "neverthrow"

type Form = { fields: string[] }

type Empty = Record<never, never>

type CtxOk<TCtx extends object> = { ok: true } & TCtx
type CtxFail = { ok: false; message: string }
type AnyCtx<TCtx extends object> = CtxOk<TCtx> | CtxFail | Result<TCtx, Error>

interface Options<TCtx extends object, TData extends object = Empty> {
  readonly resolveContext: (formData: Form) => Promise<AnyCtx<TCtx>>
  readonly audit?: (ctx: TCtx) => string
  readonly run: (tools: { ctx: TCtx; formData: Form }) => Promise<Result<string | TData, Error>>
}

type Disc<TCtx extends object> = CtxOk<TCtx> | CtxFail

function normalize<TCtx extends object>(raw: AnyCtx<TCtx>): { ok: true; value: TCtx } | { ok: false; message: string } {
  if (isDisc(raw)) {
    if (raw.ok) {
      const { ok: _, ...ctx } = raw
      return { ok: true, value: ctx as unknown as TCtx }
    }
    return { ok: false, message: raw.message }
  }
  const result = raw as Result<TCtx, Error>
  if (result.isErr()) {
    return { ok: false, message: result.error.message }
  }
  return { ok: true, value: result.value }
}

function isDisc<TCtx extends object>(raw: AnyCtx<TCtx>): raw is Disc<TCtx> {
  return typeof raw === "object" && raw !== null && "ok" in raw && typeof (raw as Record<string, unknown>).ok === "boolean"
}

function create<TCtx extends object, TData extends object = Empty>(options: Options<TCtx, TData>): (formData: Form) => Promise<string> {
  return async (formData: Form): Promise<string> => {
    const n = normalize(await options.resolveContext(formData))
    if (!n.ok) return "fail " + n.message
    const r = await options.run({ ctx: n.value, formData })
    return r.isErr() ? "err " + r.error.message : "ok " + String(r.value) + " " + (options.audit?.(n.value) ?? "-")
  }
}

type Admin = { tenantId: string; userId: string }

async function requireAdmin(): Promise<Result<Admin, Error>> {
  return ok({ tenantId: "t1", userId: "u1" })
}

const action = create({
  resolveContext: () => requireAdmin(),
  audit: (ctx) => ctx.tenantId,
  run: async ({ ctx }) => {
    if (ctx.userId === "") return err(new Error("no user"))
    return ok("hecho " + ctx.userId)
  },
})

async function direct(): Promise<{ ok: true } & Admin> {
  return { ok: true, tenantId: "t2", userId: "u2" }
}

const action2 = create({
  resolveContext: () => direct(),
  run: async ({ ctx }) => ok(ctx.tenantId + "/" + ctx.userId),
})

export async function main(): Promise<void> {
  console.log(await action({ fields: [] }))
  console.log(await action2({ fields: [] }))
}
