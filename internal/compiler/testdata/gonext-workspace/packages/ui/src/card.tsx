"use client"
import { useState } from "react"
import type { ReactNode } from "react"
import type { CounterProps } from "./types"

// Components as consts, typed by props the program does not read.
export interface CardProps extends Partial<CounterProps> {
  readonly title: string
  readonly icon?: ReactNode
  readonly children?: ReactNode
}

export const Card = ({ title, icon, children }: CardProps) => {
  const [open] = useState(true)
  return (
    <div className="card">
      <h3>{icon}{title}</h3>
      {open && children}
    </div>
  )
}
