import { okAsync, errAsync, ResultAsync, type Result } from "neverthrow"

function lookup(id: string): ResultAsync<number, Error> {
  return id === "" ? errAsync(new Error("vacío")) : okAsync(id.length)
}

async function size(id: string): Promise<Result<number, Error>> {
  return lookup(id)
}

const run: (id: string) => Promise<Result<number, Error>> = async (id) => {
  return lookup(id + "!")
}

export async function main(): Promise<void> {
  const a = await size("abc")
  const b = await size("")
  const c = await run("xy")
  console.log(a.isOk() ? a.value : a.error.message, b.isOk() ? b.value : b.error.message, c.isOk() ? c.value : -1)
}
