function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

export async function main(): Promise<void> {
  const encoder = new TextEncoder()
  const bytes = encoder.encode("héllo €!")
  console.log(bytes.length, bytes.byteLength, encoder.encoding)
  const decoder = new TextDecoder()
  const a = bytes.subarray(0, 9)
  const b = bytes.subarray(9)
  console.log(JSON.stringify(decoder.decode(a, { stream: true })), JSON.stringify(decoder.decode(b, { stream: true })), JSON.stringify(decoder.decode()))
  console.log(JSON.stringify(new TextDecoder().decode(bytes.slice(0, 9))))
  console.log(new Uint8Array([104, 105, 300]).length, new TextDecoder().decode(new Uint8Array([104, 105, 33])))

  let cancelled = ""
  const source = new ReadableStream<Uint8Array>({
    async start(controller) {
      for (const word of ["uno", "dos", "tres"]) {
        await sleep(5)
        controller.enqueue(encoder.encode(word + ";"))
      }
      controller.close()
    },
    cancel(reason) {
      cancelled = String(reason)
    },
  })
  const seen: string[] = []
  const upper = source.pipeThrough(
    new TransformStream<Uint8Array, Uint8Array>({
      transform(chunk, controller) {
        const text = new TextDecoder().decode(chunk)
        seen.push(text)
        controller.enqueue(encoder.encode(text.toUpperCase()))
      },
      flush(controller) {
        controller.enqueue(encoder.encode("FIN"))
      },
    }),
  )
  const text = await new Response(upper).text()
  console.log(text, seen.join(","), JSON.stringify(cancelled))

  let ticks = 0
  let stopped = false
  const endless = new ReadableStream<Uint8Array>({
    start(controller) {
      controller.enqueue(encoder.encode("x"))
    },
    cancel() {
      stopped = true
    },
  })
  await endless.cancel("bye")
  ticks++
  console.log(stopped, ticks, new Response("hola").body !== null, new Response(null).body === null)
  console.log(await new Response(new Response("relay").body).text())
}
