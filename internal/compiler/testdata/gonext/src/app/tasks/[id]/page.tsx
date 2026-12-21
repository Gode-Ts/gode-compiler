import Image from "next/image"
import { notFound } from "next/navigation"
import { findTask } from "@/lib/data"

type Props = { params: Promise<{ id: string }> }

export async function generateMetadata({ params }: Props) {
  const { id } = await params
  const task = await findTask(id)
  return { title: task ? task.title : "No encontrada" }
}

export default async function TaskPage({ params }: Props) {
  const { id } = await params
  const task = await findTask(id)
  if (!task) notFound()
  return (
    <article>
      <h1>{task.title}</h1>
      <p>Estado: {task.done ? "hecha" : "pendiente"}</p>
      <Image src="/logo.png" alt="Logo" width={40} height={40} unoptimized />
    </article>
  )
}
