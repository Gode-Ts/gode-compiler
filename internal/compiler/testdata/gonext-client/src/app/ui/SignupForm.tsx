"use client"
import { useActionState } from "react"
import type { Signup } from "../actions"

export function SignupForm({ action }: { action: (prev: Signup, formData: FormData) => Promise<Signup> }) {
  const [state, formAction] = useActionState(action, { ok: false, message: "", tries: 0 })
  return <form action={formAction} className="signup"><p>{state.message}</p></form>
}
