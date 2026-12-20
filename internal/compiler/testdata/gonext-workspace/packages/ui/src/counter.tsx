"use client"
import { useState } from "react"
import type { CounterProps } from "./types"

export function Counter({ start, label }: CounterProps) {
  const [n, setN] = useState(start)
  return (
    <div className="counter">
      <p>{label}: {n}</p>
      <button onClick={() => setN(n + 1)}>+1</button>
    </div>
  )
}
