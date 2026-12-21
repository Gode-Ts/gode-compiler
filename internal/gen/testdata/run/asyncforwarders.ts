async function renderView(title: string, count: number): Promise<string> {
  return `<h1>${title}</h1><p>${count}</p>`
}

export class TasksPage {
  static render(...args: Parameters<typeof renderView>) {
    return renderView(...args)
  }
}

function forward(title: string) {
  return renderView(title, 1)
}

function again(title: string): Promise<string> {
  return forward(title)
}

class Loader {
  constructor(private readonly prefix: string) {}

  load(id: string) {
    return renderView(this.prefix + id, 2)
  }
}

export async function main(): Promise<void> {
  console.log(await TasksPage.render("Tareas", 3))
  console.log(await forward("uno"))
  console.log(await again("dos"))
  const pages = [await TasksPage.render("a", 1), await again("b")]
  console.log(pages.join(" | "))
  console.log(await new Loader("id-").load("7"))
}
