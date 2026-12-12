"use server"

export async function saveNote(formData: FormData): Promise<void> {
  console.log("saved " + (formData.get("note") ?? ""))
}

export async function rate(id: number, stars: number): Promise<void> {
  console.log("rated " + id + " " + stars)
}

export type Signup = { ok: boolean; message: string; tries: number }

export async function signup(prev: Signup, formData: FormData): Promise<Signup> {
  const email = String(formData.get("email") ?? "")
  if (!email.includes("@")) return { ok: false, message: "falta el @", tries: prev.tries + 1 }
  return { ok: true, message: "hola " + email, tries: prev.tries + 1 }
}
