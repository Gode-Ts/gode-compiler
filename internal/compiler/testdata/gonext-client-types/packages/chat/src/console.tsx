"use client"
import { useState } from "react"
import type { Reminder } from "./reminder"

export interface ChatMessage {
  readonly id: string
  readonly refs: readonly string[]
}

export interface ConsoleProps {
  readonly title?: string | undefined
  readonly messages: readonly ChatMessage[]
  readonly reminder?: Reminder | undefined
}

export function Console({ title, messages }: ConsoleProps) {
  const [open, setOpen] = useState(false)
  return (
    <div className="console">
      <p>{title ?? "Chat"}: {messages.length}</p>
      <button onClick={() => setOpen(!open)}>{open ? "cerrar" : "abrir"}</button>
    </div>
  )
}
