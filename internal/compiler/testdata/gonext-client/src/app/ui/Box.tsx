"use client"
import { useState } from "react"
import type { ReactNode } from "react"

export function Box({ title, children }: { title: string; children: ReactNode }) {
  const [open, setOpen] = useState(true)
  return (
    <section>
      <h2 onClick={() => setOpen(!open)}>{title}</h2>
      {open && <div className="body">{children}</div>}
    </section>
  )
}
