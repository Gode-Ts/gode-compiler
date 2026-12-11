import { Suspense } from "react"

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

async function Stats({ ms }: { ms: number }) {
  await sleep(ms)
  return <ul><li>tardó {ms} ms</li></ul>
}

function Card({ title, ms }: { title: string; ms: number }) {
  return <section><h2>{title}</h2><Stats ms={ms} /></section>
}

export default async function Page() {
  await sleep(100)
  return (
    <main>
      <h1>Lento</h1>
      <Suspense fallback={<p>cargando stats…</p>}>
        <Card title="Stats" ms={200} />
      </Suspense>
    </main>
  )
}
