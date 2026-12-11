// A function returning never ends the code after its call, and narrows.
function notFound(): never {
  throw new Error("NEXT_NOT_FOUND")
}
type T = { title: string }
function find(id: string): T | undefined { return id === "1" ? { title: "a" } : undefined }
function show(id: string): string {
  const t = find(id)
  if (!t) notFound()
  return t.title
}
export function main(): void {
  console.log(show("1"))
  try { show("2") } catch (e) { console.log((e as Error).message) }
}
