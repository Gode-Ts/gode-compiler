// Functions declared in a function's body: consts of arrows, where they
// are written; value === null || value === undefined of a value that may
// be missing.
function prefill(names: string[], doc: string | null): Record<string, string> {
  const fields: Record<string, string> = {}

  function set(key: string, value: string | null | undefined) {
    if (value === null || value === undefined || value === "") return
    fields[key] = value
  }

  async function later(): Promise<number> {
    return Object.keys(fields).length
  }

  set("nombres", names.join(" "))
  set("ci", doc)
  set("vacio", "")
  void later()
  return fields
}

export function main(): void {
  console.log(JSON.stringify(prefill(["Ana", "Paz"], "123")), JSON.stringify(prefill([], null)))
}
