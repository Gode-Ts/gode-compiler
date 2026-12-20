// A server component of the package that renders one of its client
// components.
import { Counter } from "./counter"
import type { CounterProps } from "./types"

export function Panel({ title, start }: { title: string; start: CounterProps["start"] }) {
  return (
    <section className="panel">
      <h2>{title}</h2>
      <Counter start={start} label="Clicks" />
    </section>
  )
}
