import Link from "next/link"
import { listTasks } from "@/lib/data"
import { createTask, toggle } from "./actions"

type Props = { searchParams: Promise<{ error?: string }> }

function TaskRow({ id, title, done }: { id: string; title: string; done: boolean }) {
  return (
    <li className={done ? "done" : undefined}>
      <Link href={"/tasks/" + id}>{title}</Link>
      <form action={toggle.bind(null, id)}>
        <button type="submit">{done ? "Reabrir" : "Hecha"}</button>
      </form>
    </li>
  )
}

export default async function Home({ searchParams }: Props) {
  const { error } = await searchParams
  const tasks = await listTasks()
  return (
    <div>
      <h1>Tareas ({tasks.length})</h1>
      {error && <p className="error">Falta el título</p>}
      <ul>
        {tasks.map((t) => (
          <TaskRow key={t.id} id={t.id} title={t.title} done={t.done} />
        ))}
      </ul>
      <form action={createTask}>
        <input name="title" />
        <button type="submit">Agregar</button>
      </form>
    </div>
  )
}
