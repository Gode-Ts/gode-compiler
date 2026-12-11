"use server"
import { revalidatePath } from "next/cache"
import { redirect } from "next/navigation"
import { addTask, toggleTask } from "@/lib/data"

export async function createTask(formData: FormData) {
  const title = formData.get("title") as string
  if (!title) redirect("/?error=empty")
  const t = await addTask(title)
  revalidatePath("/")
  redirect("/tasks/" + t.id)
}

export async function toggle(id: string, formData: FormData) {
  await toggleTask(id)
  revalidatePath("/")
}
