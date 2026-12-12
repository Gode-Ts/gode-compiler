"use client"
import { useParams } from "next/navigation"

export function Crumbs() {
  const { slug } = useParams<{ slug: string[] }>()
  return <ol className="crumbs">{slug.map((s) => <li key={s}>{s}</li>)}</ol>
}
