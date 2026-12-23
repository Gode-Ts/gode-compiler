import type { HTMLAttributes } from "react"
import { renderToStaticMarkup } from "react-dom/server"

interface LogoProps extends HTMLAttributes<HTMLDivElement> {
  label?: string | undefined
  size?: "sm" | "md"
}

function Logo({ className, label = "Zentra", size = "md", ...props }: LogoProps) {
  return (
    <div className={"flex " + (className ?? "") + " " + size} {...props}>
      <span>{label}</span>
    </div>
  )
}

function Panel(props: { id?: string; hidden?: boolean; tabIndex?: number; "aria-label"?: string }) {
  return <section data-x="1" {...props}>p</section>
}

export async function main(): Promise<void> {
  console.log(renderToStaticMarkup(<Logo />))
  console.log(renderToStaticMarkup(<Logo className="big" id="logo" title="The logo" role="img" tabIndex={0} aria-label="Zentra" />))
  console.log(renderToStaticMarkup(<Logo hidden style={{ color: "red", padding: 4 }} label="X" size="sm" />))
  console.log(renderToStaticMarkup(<Panel />))
  console.log(renderToStaticMarkup(<Panel id="p" hidden={false} tabIndex={-1} aria-label="panel" />))
  console.log(renderToStaticMarkup(<Panel hidden aria-label="x &amp; y" />))
}
