// Generates datefmt.json.gz: how each locale writes dates for the options
// of toLocaleDateString, toLocaleTimeString, toLocaleString and
// Intl.DateTimeFormat, read from Node's ICU. Run: node gen.mjs
import { writeFileSync } from "node:fs"
import { gzipSync } from "node:zlib"

const locales = ("und en en-US en-GB en-IN en-CA en-AU es es-ES es-AR es-MX es-CL es-CO es-US es-PE es-UY es-VE " +
  "es-EC es-BO es-PY es-CR es-DO es-GT es-PR es-SV es-HN es-NI es-PA es-CU pt pt-BR pt-PT de de-DE de-AT de-CH fr " +
  "fr-FR fr-CA fr-CH it it-IT nl nl-NL ru uk pl sv nb da fi cs tr ja zh zh-CN ko hi hi-IN id ca ro hu el he ar").split(" ")

// The option sets: date fields by time fields by hour12, and the styles.
const combos = []
for (const weekday of [undefined, "short", "long"])
  for (const year of [undefined, "numeric", "2-digit"])
    for (const month of [undefined, "numeric", "2-digit", "short", "long"])
      for (const day of [undefined, "numeric", "2-digit"])
        for (const time of [[], ["hour"], ["hour", "minute"], ["hour", "minute", "second"]]) {
          const variants = time.length === 0 ? [[]] : cartesian(time.map(() => ["numeric", "2-digit"]))
          for (const v of variants)
            for (const hour12 of time.length === 0 ? [undefined] : [undefined, true, false]) {
              const o = { weekday, year, month, day }
              time.forEach((f, i) => (o[f] = v[i]))
              o.hour12 = hour12
              if (Object.values(o).some((x) => x !== undefined)) combos.push(clean(o))
            }
        }
for (const dateStyle of [undefined, "full", "long", "medium", "short"])
  for (const timeStyle of [undefined, "medium", "short"])
    if (dateStyle || timeStyle) for (const hour12 of timeStyle ? [undefined, true, false] : [undefined]) combos.push(clean({ dateStyle, timeStyle, hour12 }))

function cartesian(lists) {
  return lists.reduce((acc, l) => acc.flatMap((a) => l.map((x) => [...a, x])), [[]])
}
function clean(o) {
  return Object.fromEntries(Object.entries(o).filter(([, v]) => v !== undefined))
}
const keyOf = (o) => Object.entries(o).map(([k, v]) => `${k}=${v}`).join(",")

const templates = [""], templateIdx = new Map([["", 0]])
const names = [], nameIdx = new Map()
const nameRef = (list) => {
  const k = list.join("\u0000")
  if (!nameIdx.has(k)) { nameIdx.set(k, names.length); names.push(list) }
  return nameIdx.get(k)
}
const utc = (y, mo, d, h, mi, s) => new Date(Date.UTC(y, mo, d, h, mi, s))
const ref = utc(2024, 0, 5, 3, 4, 5) // Friday 5 January 2024, 03:04:05
const isNum = (s) => /^\d+$/.test(s)

function template(loc, o) {
  const f = new Intl.DateTimeFormat(loc, { ...o, timeZone: "UTC" })
  const parts = f.formatToParts(ref)
  const valueAt = (d, type) => f.formatToParts(d).find((p) => p.type === type)?.value.replaceAll("\u202f", " ")
  let t = ""
  for (const p of parts) {
    switch (p.type) {
      case "literal":
        // format() writes a space where formatToParts has U+202F.
        t += p.value.replaceAll("\u0001", "").replaceAll("\u202f", " ")
        break
      case "year":
        if (!isNum(p.value)) return null
        t += p.value.length === 2 ? "\u0001y\u0001" : "\u0001Y\u0001"
        break
      case "month":
        if (isNum(p.value)) t += p.value.length === 2 ? "\u0001MM\u0001" : "\u0001M\u0001"
        else t += `\u0001N${nameRef([...Array(12)].map((_, m) => valueAt(utc(2024, m, 5, 3, 4, 5), "month")))}\u0001`
        break
      case "day":
        if (!isNum(p.value)) return null
        t += p.value.length === 2 ? "\u0001dd\u0001" : "\u0001d\u0001"
        break
      case "weekday":
        // 7 January 2024 is a Sunday.
        t += `\u0001W${nameRef([...Array(7)].map((_, w) => valueAt(utc(2024, 0, 7 + w, 3, 4, 5), "weekday")))}\u0001`
        break
      case "hour": {
        if (!isNum(p.value)) return null
        const v0 = valueAt(utc(2024, 0, 5, 0, 4, 5), "hour"), v12 = valueAt(utc(2024, 0, 5, 12, 4, 5), "hour"), v13 = valueAt(utc(2024, 0, 5, 13, 4, 5), "hour")
        let c
        if (Number(v13) === 13) c = Number(v0) === 0 ? "H" : "k"
        else c = Number(v12) === 12 ? "h" : "K"
        t += `\u0001${p.value.length === 2 ? c + c : c}\u0001`
        break
      }
      case "minute":
      case "second":
        if (!isNum(p.value)) return null
        t += `\u0001${p.type === "minute" ? "m" : "s"}${p.value.length === 2 ? "2" : ""}\u0001`
        break
      case "dayPeriod":
        t += `\u0001A${nameRef([valueAt(utc(2024, 0, 5, 3, 4, 5), "dayPeriod"), valueAt(utc(2024, 0, 5, 15, 4, 5), "dayPeriod")])}\u0001`
        break
      default:
        return null
    }
  }
  return t
}

// render is the Go runtime's reading of a template, to check it.
function render(t, d) {
  const y = d.getUTCFullYear(), mo = d.getUTCMonth(), day = d.getUTCDate(), h = d.getUTCHours()
  const pad = (n) => String(n).padStart(2, "0")
  return t.split("\u0001").map((s, i) => {
    if (i % 2 === 0) return s
    switch (s[0]) {
      case "Y": return String(y)
      case "y": return pad(y % 100)
      case "M": return s === "MM" ? pad(mo + 1) : String(mo + 1)
      case "N": return names[+s.slice(1)][mo]
      case "d": return s === "dd" ? pad(day) : String(day)
      case "W": return names[+s.slice(1)][d.getUTCDay()]
      case "H": case "k": case "h": case "K": {
        const v = s[0] === "H" ? h : s[0] === "k" ? (h === 0 ? 24 : h) : s[0] === "h" ? (h % 12 === 0 ? 12 : h % 12) : h % 12
        return s.length === 2 ? pad(v) : String(v)
      }
      case "m": return s === "m2" ? pad(d.getUTCMinutes()) : String(d.getUTCMinutes())
      case "s": return s === "s2" ? pad(d.getUTCSeconds()) : String(d.getUTCSeconds())
      case "A": return names[+s.slice(1)][h < 12 ? 0 : 1]
    }
  }).join("")
}

const checks = [utc(2024, 0, 5, 3, 4, 5), utc(1999, 11, 31, 23, 59, 59), utc(2025, 5, 15, 0, 0, 0), utc(2000, 1, 29, 12, 30, 7), utc(2031, 8, 9, 13, 5, 50), utc(1970, 6, 4, 11, 45, 0)]
const table = {}
let bad = 0
for (const loc of locales) {
  const row = []
  for (const o of combos) {
    let t = template(loc, o)
    if (t !== null) {
      const f = new Intl.DateTimeFormat(loc, { ...o, timeZone: "UTC" })
      if (checks.some((d) => render(t, d) !== f.format(d))) t = null
    }
    if (t === null) { bad++; row.push(0); continue }
    if (!templateIdx.has(t)) { templateIdx.set(t, templates.length); templates.push(t) }
    row.push(templateIdx.get(t))
  }
  table[loc] = row
}
const out = { node: process.version, icu: process.versions.icu, locales, combos: combos.map(keyOf), templates, names, table }
writeFileSync(new URL("datefmt.json.gz", import.meta.url), gzipSync(JSON.stringify(out), { level: 9 }))
console.log(`${combos.length} option sets, ${locales.length} locales, ${templates.length} templates, ${names.length} name lists, ${bad} left out`)
