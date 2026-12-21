interface PercentOptions {
  maximumFractionDigits?: number
  minimumFractionDigits?: number
}

interface CurrencyOptions {
  currency?: string
  grouping?: boolean
}

function percent(locale: string, value: number, opts?: PercentOptions): string {
  return new Intl.NumberFormat(locale, {
    maximumFractionDigits: opts?.maximumFractionDigits,
    minimumFractionDigits: opts?.minimumFractionDigits,
    style: "percent",
  }).format(value)
}

function money(value: number, opts?: CurrencyOptions): string {
  return new Intl.NumberFormat("es-UY", {
    style: "currency",
    currency: opts?.currency ?? "UYU",
    useGrouping: opts?.grouping,
  }).format(value)
}

export async function main(): Promise<void> {
  console.log(percent("es-UY", 0.12345), percent("es-UY", 0.12345, { maximumFractionDigits: 2 }), percent("en-US", 0.5, { minimumFractionDigits: 1 }))
  console.log(money(1234567.5), money(1234567.5, { grouping: false }), money(99, { currency: "USD", grouping: true }))
}
