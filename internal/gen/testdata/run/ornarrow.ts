type Tab = "informacion" | "viajes" | "valoraciones"
type StatusFilter = "all" | "completed" | "cancelled"

function resolveTab(value: string | string[] | undefined): Tab {
  const tab = Array.isArray(value) ? value[0] : value
  if (tab === "viajes" || tab === "valoraciones") return tab
  return "informacion"
}

function firstParam(value: string | string[] | undefined): string | undefined {
  return Array.isArray(value) ? value[0] : value
}

function resolveStatus(value: string | string[] | undefined): StatusFilter {
  const status = firstParam(value)
  if (status === "completed" || status === "cancelled") return status
  return "all"
}

function upper(value: string | null): string {
  if (value === "a" || value === "b") return value.toUpperCase()
  return "-"
}

function cycle(start: string | null): string {
  let mode = start
  if (mode === "a" || mode === "b") {
    mode = mode === "a" ? "b" : "c"
  }
  let n: number | null = start === null ? null : start.length
  if (n === 1) {
    n = n + 10
  }
  return `${mode ?? "none"}:${n ?? -1}`
}

export async function main(): Promise<void> {
  console.log(cycle("a"), cycle("b"), cycle("zz"), cycle(null))
  console.log(resolveTab(["viajes"]), resolveTab("valoraciones"), resolveTab(undefined), resolveTab("x"))
  console.log(resolveStatus("cancelled"), resolveStatus(["completed", "x"]), resolveStatus(undefined))
  console.log(upper("a"), upper(null), upper("c"))
}
