// A callback that returns the promise of an async call where a function
// returning a Promise is expected: it is that promise.
type PageApi = {
  render: (id: string, props: Record<string, unknown> | null) => Promise<unknown>
  count: () => number
}

async function loadTitle(id: string): Promise<string> {
  if (id === "") {
    throw new Error("empty id")
  }
  return "Title " + id
}

class Runtime {
  private renders = 0
  readonly page: PageApi = {
    render: (id, props) => this.renderPage(id, props),
    count: () => this.renders,
  }

  private async renderPage(id: string, props: Record<string, unknown> | null): Promise<unknown> {
    this.renders++
    const title = await loadTitle(id)
    return { title, props: props ?? {} }
  }
}

const fetchTwice: (n: number) => Promise<number> = (n) => double(n)

async function double(n: number): Promise<number> {
  return n * 2
}

export async function main(): Promise<void> {
  const rt = new Runtime()
  console.log(JSON.stringify(await rt.page.render("home", { a: 1 })), rt.page.count())
  try {
    await rt.page.render("", null)
  } catch (e) {
    console.log("caught", e instanceof Error ? e.message : "?", rt.page.count())
  }
  console.log(await fetchTwice(21))
}
