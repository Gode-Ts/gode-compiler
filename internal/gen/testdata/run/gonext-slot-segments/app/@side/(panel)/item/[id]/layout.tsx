export async function generateMetadata({ params }: { params: Promise<{ id: string }> }) {
  return { title: "Side item", description: "Side " + (await params).id }
}

export default async function Layout({ children, params }: { children: React.ReactNode; params: Promise<{ id: string }> }) {
  return <article data-id={(await params).id}>{children}</article>
}
