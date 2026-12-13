export const metadata = { title: "Item" }

export default async function Item({ params }: { params: Promise<{ id: string }> }) {
  return <h1>item {(await params).id}</h1>
}
