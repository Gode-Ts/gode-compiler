// Server-sent events: a ReadableStream whose start pushes at once and then
// on an interval, piped through a TransformStream that numbers each event,
// sent by gonext as the chunks come; cancel runs when the client goes away.
import { streamCancelled } from "./state"

let pushes = 0

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

async function push(): Promise<{ tick: number }> {
  await sleep(5)
  pushes++
  return { tick: pushes }
}

export async function GET(request: Request): Promise<Response> {
  const encoder = new TextEncoder()
  const decoder = new TextDecoder()
  let interval: ReturnType<typeof setInterval> | null = null
  let closed = false
  const source = new ReadableStream<Uint8Array>({
    async start(controller) {
      async function emit() {
        if (closed) return
        const payload = await push()
        if (!closed) {
          controller.enqueue(encoder.encode(`event: tick\ndata: ${JSON.stringify(payload)}\n\n`))
        }
      }
      await emit()
      if (!closed) {
        interval = setInterval(() => void emit(), 40)
      }
    },
    cancel() {
      closed = true
      if (interval) {
        clearInterval(interval)
        interval = null
      }
      streamCancelled()
    },
  })
  let sequence = 0
  const numbered = source.pipeThrough(
    new TransformStream<Uint8Array, Uint8Array>({
      transform(chunk, controller) {
        sequence += 1
        controller.enqueue(encoder.encode(`id: ${sequence}\n` + decoder.decode(chunk, { stream: true })))
      },
    }),
  )
  return new Response(numbered, {
    headers: { "Content-Type": "text/event-stream; charset=utf-8", "Cache-Control": "no-cache, no-transform" },
  })
}
