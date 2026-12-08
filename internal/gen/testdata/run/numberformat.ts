// Number.prototype.toLocaleString and Intl.NumberFormat as Node's ICU
// writes numbers, the default locale read from the environment as Node
// reads it.

const xs = [1234567.891, 0.5, 1.005, 2.5, -1234.5, 1e21, 123456789012345680000, 0.0001234, NaN, Infinity, -Infinity, -0, 999.9995, 1e-7, 12345.6, 0.07, -0.0001]

const locales = ["en-US", "de-DE", "es-ES", "es-AR", "fr-FR", "pt-BR", "it-IT", "en-IN", "sv", "he", "es-ZZ", "xx", "EN-us"]

function main1(): void {
  console.log(xs.map((x) => x.toLocaleString()).join(" | "))
  for (const l of locales) {
    console.log(l, xs.map((x) => x.toLocaleString(l)).join(" | "))
    console.log(l, [1234.5, -2, 0.255].map((x) => x.toLocaleString(l, { style: "currency", currency: "EUR" })).join(" | "))
    console.log(l, [0.256, -0.5].map((x) => x.toLocaleString(l, { style: "percent", maximumFractionDigits: 1 })).join(" | "))
  }
  console.log(xs.map((x) => x.toLocaleString("en-US", { maximumFractionDigits: 2 })).join(" | "))
  console.log(xs.map((x) => x.toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 })).join(" | "))
  console.log(xs.map((x) => x.toLocaleString("en-US", { style: "currency", currency: "USD" })).join(" | "))
  console.log(xs.map((x) => x.toLocaleString("en-US", { style: "percent" })).join(" | "))
  const cur = ["USD", "EUR", "GBP", "JPY", "ARS", "MXN", "BRL", "CLP", "COP", "INR", "CNY", "CAD", "AUD", "CHF"]
  for (const l of ["en-US", "es-AR", "es-CL", "de-CH", "nl", "ja"]) {
    console.log(l, cur.map((c) => (-1234.567).toLocaleString(l, { style: "currency", currency: c })).join(" | "))
  }
  console.log(
    (1234.5).toLocaleString("en-US", { useGrouping: false, minimumIntegerDigits: 6 }),
    (1234.5678).toLocaleString("en-US", { maximumSignificantDigits: 2 }),
    (0.000123456).toLocaleString("en-US", { maximumSignificantDigits: 2 }),
    (5).toLocaleString("en-US", { minimumFractionDigits: 2 }),
    (1.23456).toLocaleString("en-US", { maximumFractionDigits: 0 }),
    (99.5).toLocaleString("en-US", { style: "currency", currency: "JPY" }),
    (1.5).toLocaleString("en-US", { style: "currency", currency: "USD", maximumFractionDigits: 0 }),
    (123).toLocaleString("en-US", { minimumSignificantDigits: 5 }),
    (0).toLocaleString("en-US", { minimumSignificantDigits: 3 }),
    (42).toLocaleString(["xx", "de"], { minimumFractionDigits: 1 }),
  )
}

const usd = new Intl.NumberFormat("en-US", { style: "currency", currency: "USD" })
class Report {
  private fmt: Intl.NumberFormat
  constructor(locale: string) {
    this.fmt = new Intl.NumberFormat(locale, { maximumFractionDigits: 1 })
  }
  line(label: string, v: number): string {
    return label.padEnd(8) + this.fmt.format(v)
  }
}
function main2(): void {
  console.log(usd.format(1234.5), [1, 22.5, -3].map(usd.format))
  const pct = new Intl.NumberFormat(undefined, { style: "percent" })
  console.log(pct.format(0.256))
  const r = new Report("de-DE")
  console.log(r.line("total", 12345.678), r.line("tax", 0.05))
  console.log(new Intl.NumberFormat().format(9876543.21))
}

export function main(): void {
  main1()
  main2()
}
