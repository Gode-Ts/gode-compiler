"use client"
import { useState } from "react"
import { plural } from "./fmt"

type Props = { initial: number; label: string; tags: string[] }

export default function Counter({ initial, label, tags }: Props) {
  const [n, setN] = useState(initial)
  return (
    <div className="counter">
      <p>{label}: {plural(n, "click")}</p>
      <button onClick={() => setN(n + 1)}>+1</button>
      <ul>{tags.map(t => <li key={t}>{t}</li>)}</ul>
    </div>
  )
}
