// style={styles.page}: a style read from an object of strings and numbers.
import { renderToStaticMarkup } from "react-dom/server"

const styles = {
  page: {
    minHeight: "100vh",
    display: "grid",
    padding: 24,
    margin: 0,
    lineHeight: 1.5,
    fontFamily: "system-ui, sans-serif",
  },
  badge: {
    borderRadius: 999,
    color: "#0b5",
  },
}

interface Tone {
  color?: string
  opacity?: number
  background: string | null
}

function Badge({ label, tone }: { label: string; tone: Tone }) {
  return <span style={tone}>{label}</span>
}

function Page() {
  return (
    <main style={styles.page}>
      <span style={styles.badge}>12 km</span>
      <Badge label="a" tone={{ color: "red", background: null }} />
      <Badge label="b" tone={{ opacity: 0.5, background: "#fff" }} />
      <Badge label="c" tone={{ background: null }} />
    </main>
  )
}

export async function main(): Promise<void> {
  console.log(renderToStaticMarkup(<Page />))
}
