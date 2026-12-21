interface Settings {
  id: string
  cashEnabled: boolean
  transferEnabled: boolean
  qrEnabled: boolean
  note: string | null
}

function enabled(row: Pick<Settings, "cashEnabled" | "transferEnabled" | "qrEnabled">): string[] {
  const methods: string[] = []
  if (row.cashEnabled) methods.push("cash")
  if (row.transferEnabled) methods.push("transfer")
  if (row.qrEnabled) methods.push("qr")
  return methods
}

function label(item: { id: string; note: string | null }): string {
  return `${item.id}:${item.note ?? "-"}`
}

export async function main(): Promise<void> {
  const row: Settings = { id: "s1", cashEnabled: true, transferEnabled: false, qrEnabled: true, note: null }
  console.log(enabled(row).join(","), enabled({ cashEnabled: false, transferEnabled: true, qrEnabled: false }).join(","))
  console.log(label(row))
}
