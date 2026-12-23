interface Redirect {
  readonly from: string
  readonly to: string
}

interface AppContract {
  id: string
  redirects: readonly Redirect[]
}

const appRedirects = [] as const
const otherRedirects = [{ from: "/a", to: "/b" }] as const

function define(c: AppContract): AppContract {
  return c
}

function count(xs: readonly Redirect[]): number {
  return xs.length
}

export async function main(): Promise<void> {
  const app = define({ id: "admin", redirects: appRedirects })
  console.log(app.id, app.redirects.length, JSON.stringify(app.redirects))
  console.log(count(appRedirects), count(otherRedirects), appRedirects.length)
  const names: string[] = [...app.redirects.map((r) => r.from), "z"]
  console.log(names.join(","))
}
