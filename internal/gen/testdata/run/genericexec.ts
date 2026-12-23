import { err, ok, type Result } from "neverthrow"

type Form = { fields: string[] }

type Empty = Record<never, never>

type CtxOk<TCtx extends object> = { ok: true } & TCtx
type CtxFail = { ok: false; message: string }
type AnyCtx<TCtx extends object> = CtxOk<TCtx> | CtxFail | Result<TCtx, Error>

interface Handler<TResult> {
  handle(input: unknown): Promise<Result<TResult, Error>>
}

export interface Tools<TCtx extends object> {
  readonly ctx: TCtx
  readonly formData: Form
  readonly exec: <TResult>(handler: Handler<TResult>, input: unknown) => Promise<Result<TResult, Error>>
}

type Resolver<TCtx extends object> = (formData: Form) => Promise<AnyCtx<TCtx>>

export interface Options<TCtx extends object, TData extends object = Empty> {
  readonly resolveContext: Resolver<TCtx>
  readonly audit?: (ctx: TCtx) => string
  readonly run: (tools: Tools<TCtx>) => Promise<Result<string | TData, Error>>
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

export function create<TCtx extends object, TData extends object = Empty>(options: Options<TCtx, TData>): (formData: Form) => Promise<string> {
  return async (formData: Form): Promise<string> => {
    const n = normalize(await options.resolveContext(formData))
    if (!n.ok) return "fail " + n.message
    const exec: Tools<TCtx>["exec"] = async (handler, input) => {
      return handler.handle(input)
    }
    const r = await options.run({ ctx: n.value, formData, exec })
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

const saveUser: Handler<{ id: string; created: boolean }> = {
  async handle(input: unknown): Promise<Result<{ id: string; created: boolean }, Error>> {
    return ok({ id: "id-" + String(input), created: true })
  },
}

const action2 = create({
  resolveContext: () => direct(),
  run: async ({ ctx, exec }) => {
    const saved = await exec(saveUser, ctx.userId)
    if (saved.isErr()) return err(saved.error)
    return ok(ctx.tenantId + "/" + saved.value.id + " " + saved.value.created)
  },
})

export async function main(): Promise<void> {
  console.log(await action({ fields: [] }))
  console.log(await action2({ fields: [] }))
}
