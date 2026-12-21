function readDatePart(parts: readonly Intl.DateTimeFormatPart[], type: Intl.DateTimeFormatPartTypes): string {
  return parts.find((part) => part.type === type)?.value ?? ""
}

function createFormat(locale: string, timeZone: string) {
  const calendarDateFmt = new Intl.DateTimeFormat("en-CA", { day: "2-digit", month: "2-digit", timeZone, year: "numeric" })
  const numericDayMonthFmt = new Intl.DateTimeFormat(locale, { day: "2-digit", month: "2-digit", timeZone })
  const time24Fmt = new Intl.DateTimeFormat(locale, { hour: "2-digit", hourCycle: "h23", minute: "2-digit", timeZone })
  const hour24Fmt = new Intl.DateTimeFormat("en-US", { hour: "2-digit", hourCycle: "h23", timeZone })
  const time12Fmt = new Intl.DateTimeFormat(locale, { hour: "numeric", hourCycle: "h12", minute: "2-digit", timeZone })
  return {
    calendarDate(d: Date): string {
      const parts = calendarDateFmt.formatToParts(d)
      return `${readDatePart(parts, "year")}-${readDatePart(parts, "month")}-${readDatePart(parts, "day")}`
    },
    numericDayMonth(d: Date): string {
      return numericDayMonthFmt
        .formatToParts(d)
        .map((part) => (part.type === "day" || part.type === "month" ? part.value.padStart(2, "0") : part.value))
        .join("")
    },
    time24(d: Date): string {
      return time24Fmt.format(d)
    },
    hour24(d: Date): number {
      return Number(readDatePart(hour24Fmt.formatToParts(d), "hour"))
    },
    time12(d: Date): string {
      return time12Fmt.format(d)
    },
  }
}

export async function main(): Promise<void> {
  const d = new Date(Date.UTC(2024, 0, 5, 3, 4, 5))
  const late = new Date(Date.UTC(2024, 6, 9, 23, 59, 0))
  for (const { loc, tz } of [{ loc: "es-UY", tz: "America/Montevideo" }, { loc: "en-US", tz: "UTC" }, { loc: "es", tz: "UTC" }]) {
    const f = createFormat(loc, tz)
    console.log(loc, f.calendarDate(d), f.numericDayMonth(d), f.time24(d), f.hour24(d), f.time24(late), f.hour24(late), f.time12(d), f.time12(late))
  }
  const parts = new Intl.DateTimeFormat("es-UY", { dateStyle: "medium", timeZone: "UTC" }).formatToParts(late)
  console.log(JSON.stringify(parts))
  const midnight = new Date(Date.UTC(2024, 0, 5, 0, 4, 0))
  const h11 = new Intl.DateTimeFormat("en-US", { hour: "numeric", minute: "2-digit", hourCycle: "h11", timeZone: "UTC" })
  const h24 = new Intl.DateTimeFormat("en-US", { hour: "numeric", minute: "2-digit", hourCycle: "h24", timeZone: "UTC" })
  console.log(h11.format(midnight), h11.format(late), h24.format(midnight), h24.format(late))
}
