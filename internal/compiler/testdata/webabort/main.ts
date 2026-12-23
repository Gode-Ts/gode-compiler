function withRotation(request: Request, ms: number): { readonly cleanup: () => void; readonly runtimeRequest: Request } {
  const controller = new AbortController()
  let timer: ReturnType<typeof setTimeout> | undefined

  const cleanup = () => {
    if (timer) {
      clearTimeout(timer)
      timer = undefined
    }
    request.signal.removeEventListener("abort", abortFromClient)
  }
  const abortFromClient = () => {
    cleanup()
    controller.abort(request.signal.reason)
  }
  const rotate = () => {
    cleanup()
    controller.abort(new DOMException("SSE connection rotation", "TimeoutError"))
  }

  request.signal.addEventListener("abort", abortFromClient, { once: true })
  timer = setTimeout(rotate, ms)
  if (request.signal.aborted) {
    abortFromClient()
  }
  return { cleanup, runtimeRequest: new Request(request, { signal: controller.signal }) }
}

function describe(reason: unknown): string {
  return reason instanceof DOMException ? reason.name + ": " + reason.message : String(reason)
}

export async function main(): Promise<void> {
  const client = new AbortController()
  const first = withRotation(new Request("http://x/sse", { signal: client.signal }), 30)
  first.runtimeRequest.signal.addEventListener("abort", () => console.log("first aborted:", describe(first.runtimeRequest.signal.reason)))
  console.log(first.runtimeRequest.url, first.runtimeRequest.signal.aborted)
  await new Promise((resolve) => setTimeout(resolve, 60))

  const other = new AbortController()
  const second = withRotation(new Request("http://x/sse2", { signal: other.signal }), 1000)
  let calls = 0
  second.runtimeRequest.signal.onabort = () => {
    calls++
  }
  other.abort("client gone")
  other.abort("again")
  console.log("second:", second.runtimeRequest.signal.aborted, describe(second.runtimeRequest.signal.reason), calls)

  const third = withRotation(new Request("http://x/sse3"), 1000)
  third.cleanup()
  console.log("third:", third.runtimeRequest.signal.aborted)

  const done = new AbortController()
  done.abort()
  try {
    done.signal.throwIfAborted()
  } catch (error) {
    console.log("thrown:", describe(error))
  }
  console.log(AbortSignal.abort("x").aborted, describe(AbortSignal.abort().reason))
}
