import { NextRequest, NextResponse } from "next/server"
import { listTasks, addTask } from "@/lib/data"

export async function GET(request: NextRequest) {
  const q = request.nextUrl.searchParams.get("q") ?? ""
  const tasks = await listTasks()
  return NextResponse.json(tasks.filter((t) => t.title.toLowerCase().includes(q.toLowerCase())))
}

export async function POST(request: Request) {
  const body = await request.json<{ title: string }>()
  const t = await addTask(body.title)
  return NextResponse.json(t, { status: 201 })
}
