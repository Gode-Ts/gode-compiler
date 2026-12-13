import { Suspense } from "react"

async function Detail({ id }: { id: string }) {
  await new Promise<void>((resolve) => setTimeout(resolve, 120))
  return <b>side {id}</b>
}

export default async function Item({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params
  if (id === "inner") {
    return <Suspense fallback={<i>detail</i>}><Detail id={id} /></Suspense>
  }
  if (id === "slow") {
    return <Detail id={id} />
  }
  return <b>side {id}</b>
}
