import { Suspense } from "react"
import { Clock } from "clockkit"

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

async function Stats({ ms, since }: { ms: number; since: Clock }) {
  await sleep(ms)
  // An npm object of the page meets one made here, in the boundary's
  // goroutine: both in the same JavaScript runtime.
  return <ul><li>tardó {ms} ms</li><li>en total {since.plus(new Clock(ms))} ms</li></ul>
}

function Card({ title, ms, since }: { title: string; ms: number; since: Clock }) {
  return <section><h2>{title}</h2><Stats ms={ms} since={since} /></section>
}

export default async function Page() {
  await sleep(100)
  const since = new Clock(100)
  return (
    <main>
      <h1>Lento</h1>
      <Suspense fallback={<p>cargando stats…</p>}>
        <Card title="Stats" ms={200} since={since} />
      </Suspense>
    </main>
  )
}
