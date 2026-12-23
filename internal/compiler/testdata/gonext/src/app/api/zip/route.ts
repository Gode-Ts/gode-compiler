// next/headers imported as the program runs, as a module that runs
// outside of a request too does.
async function clientIp(): Promise<string> {
  try {
    const { headers } = await import("next/headers.js")
    const requestHeaders = await headers()
    return requestHeaders.get("x-real-ip")?.trim() || "unknown"
  } catch {
    return "unknown"
  }
}

export async function GET(): Promise<Response> {
  return Response.json({ ip: await clientIp() })
}
