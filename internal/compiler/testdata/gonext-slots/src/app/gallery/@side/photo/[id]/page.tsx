export default async function About({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params
  return <b>sobre la foto {id}</b>
}
