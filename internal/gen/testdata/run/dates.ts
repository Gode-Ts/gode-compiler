// Date: construction, fields in UTC and local time, setters with overflow,
// parsing, comparison, ISO and JSON text, and invalid dates.

interface Event {
  name: string
  at: Date
  until?: Date
}

function describe(d: Date): string {
  return `${d.getUTCFullYear()}-${d.getUTCMonth() + 1}-${d.getUTCDate()} ${d.getUTCHours()}:${d.getUTCMinutes()} day ${d.getUTCDay()}`
}

function iso(d: Date): string {
  return d.toISOString()
}

function laterOf(a: Date, b: Date): Date {
  return a > b ? a : b
}

export function main(): void {
  const d = new Date(Date.UTC(2024, 1, 29, 23, 30, 15, 250))
  console.log(d.getTime(), describe(d), d.getUTCSeconds(), d.getUTCMilliseconds())
  console.log(d.toISOString(), d.toUTCString())
  console.log(d)

  const e = new Date(d)
  e.setUTCDate(e.getUTCDate() + 1)
  console.log(iso(e), d === e, d < e, laterOf(d, e) === e, +e - +d)
  e.setUTCMonth(13, 31)
  console.log(iso(e))
  e.setUTCHours(-1)
  console.log(iso(e), e.setUTCFullYear(2000), e.getUTCFullYear())

  console.log(Date.parse("2024-03-10"), Date.parse("2024-03-10T12:00:00Z"), Date.parse("2024-03-10T12:00:00.5+02:00"))
  console.log(new Date("2024-03-10T12:00:00.123Z").getTime(), new Date(0).toISOString(), new Date(-1).toISOString())
  console.log(new Date("+012345-01-01T00:00:00Z").toISOString(), new Date(-62198755200000).toISOString())
  console.log(Date.parse("Sun, 10 Mar 2024 12:00:00 GMT"), Date.parse("10 Mar 2024 08:00 GMT+0100"))

  const bad = new Date("not a date")
  console.log(bad, bad.getTime(), bad.getUTCFullYear(), bad.toUTCString(), bad.setUTCDate(3), isNaN(bad.getTime()))
  console.log(bad.setUTCFullYear(1999), iso(bad))
  try {
    console.log(new Date(Number("nope")).toISOString())
  } catch (err) {
    console.log("caught", err.message)
  }

  const ev: Event = { name: "launch", at: new Date(Date.UTC(2025, 0, 1)) }
  console.log(JSON.stringify(ev), JSON.stringify([new Date(86400000), new Date(Number("nope"))]))
  const later: Event = { name: "x", at: ev.at, until: new Date(ev.at.getTime() + 3600000) }
  console.log(JSON.stringify(later), later.until)
  later.at.setUTCFullYear(2030)
  console.log(ev.at.getUTCFullYear(), typeof ev.at)

  const dates = [new Date(Date.UTC(2020, 5, 1)), new Date(Date.UTC(2019, 0, 1)), new Date(Date.UTC(2021, 11, 31))]
  let first = dates[0]
  for (const x of dates) {
    if (x < first) {
      first = x
    }
  }
  console.log(first.toISOString(), dates.map((x) => x.toISOString()).join(" "))
  console.log(Date.UTC(99, 0), Date.UTC(2024), new Date(8.64e15 + 1).getTime())

  // Local time follows the process's time zone, as in Node.
  const local = new Date(2024, 0, 31, 10, 20, 30)
  console.log(local.getFullYear(), local.getMonth(), local.getDate(), local.getHours(), local.getMinutes(), local.getSeconds(), local.getDay())
  local.setMonth(1)
  console.log(local.getMonth(), local.getDate(), local.toDateString())
  console.log(new Date(2024, 0, 1).getTime() - Date.UTC(2024, 0, 1) === new Date(2024, 0, 1).getTimezoneOffset() * 60000)
  // The run test sets TZ=America/New_York: 02:30 on 2024-03-10 does not
  // exist and moves on; 01:30 on 2024-11-03 happens twice and is the first.
  const gap = new Date(2024, 2, 10, 2, 30)
  const twice = new Date(2024, 10, 3, 1, 30)
  console.log(gap.getHours(), gap.getMinutes(), gap.toISOString(), twice.toISOString(), twice.getTimezoneOffset())
  twice.setHours(twice.getHours() + 1)
  console.log(twice.toISOString(), new Date(2024, 10, 3, 1, 30, 0, 0).getTimezoneOffset())
  console.log(new Date("2024-03-10T12:00:00").getHours(), new Date("2024/03/10").getDate(), new Date("Mar 10 2024 15:30").getMinutes())
}
