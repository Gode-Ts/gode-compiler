// JSX as React renders it: components, children, lists, conditions, attributes, style, select and textarea.
import { renderToStaticMarkup } from "react-dom/server"
import type { ReactNode } from "react"

interface Task { id: number; title: string; done: boolean; tags: string[]; note?: string }

function Badge({ label, tone }: { label: string; tone?: string }) {
  return <span className={"badge " + (tone ?? "gray")}>{label}</span>
}

function Card({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="card">
      <h2>{title}</h2>
      {children}
    </section>
  )
}

function TaskRow({ task }: { task: Task }) {
  return (
    <li className={task.done ? "done" : ""} data-id={task.id}>
      <input type="checkbox" checked={task.done} readOnly />
      {task.title} &amp; más
      {task.tags.length > 0 && <small>{task.tags.join(", ")}</small>}
      {task.note ? <em>{task.note}</em> : null}
      {task.tags.map((t) => <Badge label={t} tone="blue" />)}
    </li>
  )
}

export function main(): void {
  const tasks: Task[] = [
    { id: 1, title: "Comprar <pan>", done: false, tags: ["casa"], note: "\"urgente\"" },
    { id: 2, title: "Leer", done: true, tags: [] },
  ]
  const count = tasks.filter((t) => !t.done).length
  const html = renderToStaticMarkup(
    <Card title={`Tareas (${count})`}>
      <ul style={{ marginTop: 4, fontSize: "14px", opacity: 0.5 }}>
        {tasks.map((t) => <TaskRow task={t} />)}
      </ul>
      <>
        <p>
          Total: {tasks.length} — pendientes {count}
        </p>
        <br />
      </>
      <select value="b"><option value="a">A</option><option value="b">B</option></select>
      <textarea defaultValue="hola" />
      {0 && <b>no</b>}
    </Card>,
  )
  console.log(html)
}
