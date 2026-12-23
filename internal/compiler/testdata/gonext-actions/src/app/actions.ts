"use server"
import { secret } from "./secret"

export type Count = { n: number; by: string }

export async function bump(step: number): Promise<void> {
  console.log("bump " + step + " " + secret)
}

function counter(by: string): (prev: Count, formData: FormData) => Promise<Count> {
  return async (prev: Count, formData: FormData): Promise<Count> => {
    return { n: prev.n + Number(String(formData.get("step") ?? "1")), by: by + secret.length }
  }
}

// An action made by a function, as createZentraOrchestratedAction makes
// one.
export const bumpConst = counter("c")
