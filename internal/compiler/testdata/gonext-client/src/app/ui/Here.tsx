"use client"
import { usePathname, useSearchParams } from "next/navigation"

export function Here() {
  const params = useSearchParams()
  return <p className="here">{usePathname() + " tab=" + (params.get("tab") ?? "-") + " n=" + params.size}</p>
}
