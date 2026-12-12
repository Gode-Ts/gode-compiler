import { Here } from "./ui/Here"

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return <html lang="es"><body><Here />{children}</body></html>
}
