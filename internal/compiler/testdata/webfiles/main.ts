function subject(value: FormDataEntryValue | null): "driver" | "passenger" | null {
  return value === "driver" || value === "passenger" ? value : null
}

function cents(value: FormDataEntryValue | null): number {
  const raw = typeof value === "string" ? value.trim() : ""
  return raw ? Math.round(Number(raw) * 100) : 0
}

function isImage(file: File): boolean {
  return ["image/png", "image/jpeg"].includes(file.type.toLowerCase())
}

export async function main(): Promise<void> {
  const form = new FormData()
  form.append("subjectType", "driver")
  form.append("price", " 12.5 ")
  form.append("photo", new File(["héllo"], "a.png", { type: "IMAGE/PNG" }))
  form.append("raw", new Blob(["ab"], { type: "text/plain" }), "notes.txt")
  form.set("subjectType", "passenger")

  const file = form.get("photo")
  const id = String(form.get("subjectId") ?? "").trim()
  console.log(subject(form.get("subjectType")), subject(form.get("photo")), cents(form.get("price")), cents(null), JSON.stringify(id))
  if (!(file instanceof File)) {
    console.log("no file")
    return
  }
  console.log(file.name, file.size, file.type, isImage(file), await file.text())
  const raw = form.get("raw")
  if (raw instanceof File) {
    console.log(raw.name, raw.size, raw.type, await raw.text())
  }
  console.log([...form.keys()].join(","), form.getAll("subjectType").length, form.has("nope"), typeof form.get("price"))
  const blob = new Blob(["x", new Blob(["yz"])])
  console.log(blob.size, blob.type === "", await blob.text())
}
