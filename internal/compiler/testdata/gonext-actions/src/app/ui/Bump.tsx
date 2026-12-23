"use client"
// A client component that imports server actions, as Next.js lets it:
// the browser calls them on the server.
import { bump, bumpConst } from "../actions"

export function Bump({ label }: { label: string }) {
  const click = () => {
    bump(1)
    bumpConst({ n: 1, by: "" }, new FormData())
  }
  return <button type="button" onClick={click}>{label}</button>
}
