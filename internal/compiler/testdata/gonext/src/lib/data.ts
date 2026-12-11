export type Task = { id: string; title: string; done: boolean }

const tasks: Task[] = [
  { id: "1", title: "Comprar pan", done: false },
  { id: "2", title: "Escribir gonext", done: true },
]

export async function listTasks(): Promise<Task[]> {
  return tasks
}

export async function findTask(id: string): Promise<Task | undefined> {
  return tasks.find((t) => t.id === id)
}

export async function addTask(title: string): Promise<Task> {
  const t: Task = { id: String(tasks.length + 1), title: title, done: false }
  tasks.push(t)
  return t
}

export async function toggleTask(id: string): Promise<void> {
  const t = tasks.find((x) => x.id === id)
  if (t) t.done = !t.done
}
