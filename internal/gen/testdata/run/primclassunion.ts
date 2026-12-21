class Blob2 {
  constructor(readonly name: string, readonly size: number) {}
}

type Entry = string | Blob2

function get(form: Map<string, Entry>, key: string): Entry | null {
  return form.get(key) ?? null
}

function kind(value: Entry | null): "driver" | "passenger" | null {
  return value === "driver" || value === "passenger" ? value : null
}

export async function main(): Promise<void> {
  const form = new Map<string, Entry>([["subjectId", " p1 "], ["subjectType", "driver"], ["file", new Blob2("a.png", 12)]])
  const id = String(get(form, "subjectId") ?? "").trim()
  const title = get(form, "subjectId") as string
  const file = get(form, "file")
  if (!(file instanceof Blob2)) {
    console.log("no file")
    return
  }
  const t = get(form, "subjectType")
  console.log(id, title.length, kind(t), kind(get(form, "file")), file.name, file.size, typeof get(form, "subjectId") === "string")
}

class Big {
  constructor(readonly digits: string) {}
}

function show(v: number | Big): string {
  if (v === 0) return "zero"
  if (v !== 1 && v instanceof Big) return "big " + v.digits
  return v === 1 ? "one" : "other"
}

function label(v: string | Big | null): string {
  if (v !== "x" && v !== null && !(v instanceof Big)) return "str " + v.length
  return v === "x" ? "x" : v === null ? "none" : "big"
}

console.log(show(0), show(1), show(new Big("99")), label("abc"), label("x"), label(null), label(new Big("1")))
