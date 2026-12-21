"use server"
import { signIn, signOut } from "@/lib/auth"

export async function login(formData: FormData): Promise<void> {
  await signIn("credentials", formData)
}

export async function logout(): Promise<void> {
  await signOut({ redirectTo: "/" })
}
