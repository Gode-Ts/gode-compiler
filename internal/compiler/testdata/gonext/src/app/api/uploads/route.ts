import { NextResponse } from "next/server"

function role(value: FormDataEntryValue | null): "driver" | "passenger" | null {
  return value === "driver" || value === "passenger" ? value : null
}

// A multipart form's file, read and sent on with fetch.
export async function POST(request: Request) {
  const form = await request.formData()
  const file = form.get("photo")
  if (!(file instanceof File)) {
    return NextResponse.json({ error: "photo" }, { status: 400 })
  }
  const back = await fetch(new URL("/api/uploads", request.url), { method: "PUT", body: file })
  return NextResponse.json({
    name: file.name,
    size: file.size,
    type: file.type,
    text: await file.text(),
    role: role(form.get("kind")),
    title: String(form.get("title") ?? "").trim(),
    echoed: await back.text(),
    echoedType: back.headers.get("x-type"),
  })
}

export async function PUT(request: Request) {
  return new Response(await request.text(), { headers: { "x-type": request.headers.get("content-type") ?? "" } })
}
