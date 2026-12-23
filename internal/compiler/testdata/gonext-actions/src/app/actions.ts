"use server"
import { redirect, unstable_rethrow } from "next/navigation"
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

export async function listEntries(formData: FormData): Promise<string> {
  return [...formData.entries()].map(([k, v]) => k + "=" + String(v)).join("&")
}

// redirect() inside a try: unstable_rethrow lets it through, and keeps
// other errors caught.
export async function guarded(formData: FormData): Promise<string> {
  try {
    if (formData.get("go") === "1") {
      redirect("/done")
    }
    throw new Error("boom")
  } catch (e) {
    unstable_rethrow(e)
    return "caught " + (e instanceof Error ? e.message : "")
  }
}
