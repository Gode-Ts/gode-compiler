// Tagged templates: the tag is called with the template's strings and its
// values, also with type arguments.
function html(strings: TemplateStringsArray, ...values: unknown[]): string {
  let out = strings[0]
  for (let i = 0; i < values.length; i++) {
    out += `[${String(values[i])}]` + strings[i + 1]
  }
  return out
}

interface Query<T> {
  readonly text: string
  readonly params: readonly unknown[]
  readonly rows: readonly T[]
}

function sql<T>(strings: TemplateStringsArray, ...params: unknown[]): Query<T> {
  return { text: strings.join("?"), params, rows: [] }
}

interface Row {
  readonly id: string
}

export function main(): void {
  const name = "Ana"
  console.log(html`<p>Hola ${name}, tenés ${3} tareas</p>`)
  console.log(html`sin valores`)
  const q = sql<Row>`SELECT * FROM "User" WHERE "id" = ${"u1"} AND "age" > ${18}`
  console.log(q.text, JSON.stringify(q.params), q.rows.length)
  const r = sql<{ id: string; n: number }[]>`SELECT 1`
  console.log(r.text, r.params.length)
}
