interface FormatOptions {
  readonly locale?: string
  readonly timeZone?: string
}

const defaults = { locale: "es-UY", timeZone: "America/Montevideo" }

function createFormat(options: FormatOptions = {}) {
  const locale = options.locale ?? defaults.locale
  const timeZone = options.timeZone ?? defaults.timeZone
  const dateMedium = new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeZone })
  const dateTime = new Intl.DateTimeFormat(locale, { dateStyle: "short", timeStyle: "short", timeZone })
  return {
    date: (d: Date) => dateMedium.format(d),
    dateTime: (d: Date) => dateTime.format(d),
    local: (d: Date) => d.toLocaleString("en-US", { timeZone }),
  }
}

export async function main(): Promise<void> {
  const d = new Date(Date.UTC(2026, 0, 15, 2, 30))
  const uy = createFormat()
  const tokyo = createFormat({ locale: "en-US", timeZone: "Asia/Tokyo" })
  console.log(uy.date(d), "|", uy.dateTime(d), "|", uy.local(d))
  console.log(tokyo.date(d), "|", tokyo.dateTime(d), "|", tokyo.local(d))
}
