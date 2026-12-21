import type { CSSProperties } from "react"
import { renderToStaticMarkup } from "react-dom/server"

function toneStyle(status: string): CSSProperties {
  if (status === "suspended") {
    return { backgroundColor: "#FEF3F2", borderColor: "#FECDCA", color: "#B42318" }
  }
  if (status === "big") {
    return { padding: 12, lineHeight: 1.5, zIndex: 3, margin: 0, fontWeight: 600, "--accent": 4, msTransform: "none" }
  }
  return { color: " #067647 ", content: "" }
}

function themeProps(dark: boolean): { className: string; style: CSSProperties } {
  return { className: dark ? "dark" : "light", style: { colorScheme: dark ? "dark" : "light" } }
}

function Badge(props: { status: string }) {
  return <span style={toneStyle(props.status)}>{props.status}</span>
}

export async function main(): Promise<void> {
  const theme = themeProps(true)
  console.log(renderToStaticMarkup(<Badge status="suspended" />))
  console.log(renderToStaticMarkup(<Badge status="big" />))
  console.log(renderToStaticMarkup(<Badge status="ok" />))
  console.log(renderToStaticMarkup(<div className={theme.className} style={theme.style}>x</div>))
}
