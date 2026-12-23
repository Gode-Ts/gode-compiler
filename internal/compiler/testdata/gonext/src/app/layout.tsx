import type { Metadata } from "next"
import Link from "next/link"
import "./globals.css"

const appMetadata: Metadata = {
  title: "Tareas",
  description: "Gestor de tareas en gonext",
}

export const metadata: Metadata = {
  ...appMetadata,
  icons: {
    icon: "/favicon.ico",
    shortcut: "/favicon.ico",
  },
}

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="es">
      <body>
        <nav>
          <Link href="/">Inicio</Link>
        </nav>
        <main>{children}</main>
      </body>
    </html>
  )
}
