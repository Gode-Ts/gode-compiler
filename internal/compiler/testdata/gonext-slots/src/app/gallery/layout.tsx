// Two parallel routes: @side, beside the page, and @modal, over it.
export default function GalleryLayout({ children, side, modal }: { children: React.ReactNode; side: React.ReactNode; modal: React.ReactNode }) {
  return (
    <div className="gallery">
      <main>{children}</main>
      <aside>{side}</aside>
      {modal}
    </div>
  )
}
