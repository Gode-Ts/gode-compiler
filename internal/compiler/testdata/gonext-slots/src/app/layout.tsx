export const metadata = { title: "Slots" }
export default function RootLayout({ children }: { children: React.ReactNode }) {
  return <html lang="es"><body><nav>menú</nav>{children}</body></html>
}
