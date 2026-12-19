// Static methods of classes read through a class type, and a class read
// from unknown as one, as a page registry renders a page by id.
type Props = Record<string, unknown>

type Renderable = (abstract new (...args: any[]) => unknown) & {
  render: (props: Props) => string
}

class HomePage {
  static render(props: Props): string {
    return `home of ${String(props.user)}`
  }
}

class AboutPage {
  static render(props: Props): string {
    return `about (${Object.keys(props).length} props)`
  }
}

const pages: Record<string, Renderable> = { home: HomePage, about: AboutPage }

function isRenderable(value: unknown): value is Renderable {
  return typeof value === "function" && "render" in value && typeof value.render === "function"
}

function renderAny(value: unknown, props: Props): string {
  if (isRenderable(value)) {
    return value.render(props)
  }
  return "not a page"
}

export function main(): void {
  console.log(pages.home.render({ user: "ana" }))
  console.log(pages.about.render({ a: 1, b: 2 }))
  const found: unknown = pages.home
  console.log(renderAny(found, { user: "leo" }), renderAny(42, {}))
}
