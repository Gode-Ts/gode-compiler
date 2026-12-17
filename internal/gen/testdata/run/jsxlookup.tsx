// A child that falls back when a Record has no such key, as a label map
// over values that may be missing from it.
import { renderToStaticMarkup } from "react-dom/server"

const LABELS: Record<string, string> = { "task.created": "Creada", "task.done": "Hecha" }
const COUNTS: Record<string, number> = { a: 0, b: 2 }

function Event({ type }: { type: string }) {
  return <li className={type.replace(".", "-")}>{LABELS[type] ?? type} · {COUNTS[type.slice(0, 1)] ?? -1}</li>
}

export function main(): void {
  const types = ["task.created", "task.moved", "a", "b"]
  console.log(renderToStaticMarkup(<ul>{types.map((t) => <Event key={t} type={t} />)}</ul>))
}
