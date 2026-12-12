"use server"

export async function saveNote(formData: FormData): Promise<void> {
  console.log("saved " + (formData.get("note") ?? ""))
}

export async function rate(id: number, stars: number): Promise<void> {
  console.log("rated " + id + " " + stars)
}
