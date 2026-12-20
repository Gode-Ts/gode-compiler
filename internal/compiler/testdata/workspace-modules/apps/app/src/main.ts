import { describeOrder } from "@pz/lib"

export type RuntimeApi = Pick<typeof import("@pz/lib/runtime-api"), "describe" | "listModes">

/** Loaded lazily, as an app does not load the module at start. */
export const loadRuntimeApi = (): Promise<RuntimeApi> => import("@pz/lib/runtime-api")

type LocalApi = typeof import("./api")

const loadLocal = (): Promise<LocalApi> => import("./api")

export async function main(): Promise<void> {
  console.log(describeOrder({ id: "o1", total: 3 }))
  const api = await loadRuntimeApi()
  console.log(api.describe(-1), await api.listModes("t1"))
  const local = await loadLocal()
  console.log(local.greet("ana"), await local.count())
  const mod = await import("@pz/lib/runtime-api")
  console.log(mod.VERSION)
  await more()
}

export async function more(): Promise<void> {
  const { listModes } = await import("@pz/lib/facade")
  console.log(await listModes("t9"))
  const text = await import("./api").then((m) => m.greet("eva"))
  console.log(text)
  const [{ greet }, { VERSION }] = await Promise.all([import("./api"), import("@pz/lib/runtime-api")])
  console.log(greet("bo"), VERSION)
}
