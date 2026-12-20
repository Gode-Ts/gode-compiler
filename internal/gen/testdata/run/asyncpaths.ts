// An arrow returning the async call of a method of a property
// (this.pages.render(id)) where a Promise is expected.
class PageRegistry {
  async render(id: string): Promise<string> {
    if (id === "") {
      throw new Error("no page")
    }
    return "<h1>" + id + "</h1>"
  }
}

type PageApi = { render: (id: string) => Promise<unknown> }

class Runtime {
  private readonly pages = new PageRegistry()
  readonly page: PageApi = { render: (id) => this.pages.render(id) }
}

export async function main(): Promise<void> {
  const rt = new Runtime()
  console.log(await rt.page.render("home"))
  try {
    await rt.page.render("")
  } catch (e) {
    console.log("caught", e instanceof Error ? e.message : "?")
  }
}
