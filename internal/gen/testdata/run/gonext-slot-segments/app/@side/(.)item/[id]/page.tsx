export default async function Modal({ params }: { params: Promise<{ id: string }> }) {
  return <dialog open>modal {(await params).id}</dialog>
}
