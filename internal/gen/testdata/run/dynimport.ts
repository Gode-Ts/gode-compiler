// import() of a module as the program runs: its names read by a
// destructuring, or as properties of the module.
async function made(value: number) {
  const { ok, err } = await import("neverthrow")
  return value > 0 ? ok(value) : err(new Error("not positive"))
}

async function twice(value: number): Promise<number> {
  const neverthrow = await import("neverthrow")
  return neverthrow.ok(value * 2).unwrapOr(0)
}

export async function main(): Promise<void> {
  const a = await made(3)
  console.log(a.isOk() ? a.value : a.error.message)
  const b = await made(-1)
  console.log(b.isOk() ? b.value : b.error.message)
  console.log(await twice(21))
}
