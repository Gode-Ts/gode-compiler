// toLocaleDateString, toLocaleTimeString, toLocaleString and Intl.DateTimeFormat with locales, options and time zones.
export function main(): void {
  const dates = [new Date(Date.UTC(2024, 0, 5, 3, 4, 5)), new Date(Date.UTC(1999, 11, 31, 23, 59, 59)), new Date(2025, 5, 15, 0, 0, 0), new Date(Date.UTC(2000, 1, 29, 12, 30, 7))]
  for (const d of dates) {
    console.log(d.toLocaleDateString("es-AR"), "|", d.toLocaleTimeString("en-US", { timeZone: "UTC" }), "|", d.toLocaleString("de-DE", { timeZone: "UTC" }))
    console.log(d.toLocaleDateString("es-ES", { weekday: "long", year: "numeric", month: "long", day: "numeric", timeZone: "UTC" }))
    console.log(d.toLocaleDateString(undefined, { month: "short", day: "numeric" }), "|", d.toLocaleString())
    console.log(d.toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit", timeZone: "America/Argentina/Buenos_Aires" }))
    console.log(d.toLocaleString("ja", { dateStyle: "full", timeStyle: "short", timeZone: "Asia/Tokyo" }), "|", d.toLocaleString("en-US", { hour12: false, hour: "numeric", minute: "2-digit", timeZone: "UTC" }))
  }
  const fmt = new Intl.DateTimeFormat("pt-BR", { dateStyle: "medium", timeZone: "UTC" })
  console.log(dates.map((d) => fmt.format(d)).join("; "))
  const locs = ["fr", "en-US"]
  console.log(dates[0].toLocaleDateString(locs, { month: "long", year: "numeric", timeZone: "UTC" }))
  console.log(new Date(NaN).toLocaleDateString("es"), new Intl.DateTimeFormat().format(dates[1]))
}
