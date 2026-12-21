// fetch of the app's own routes: one answered, one past its timeout, and
// a port nothing listens on.
export async function GET(request: Request) {
  const self = new URL("/api/drivers", request.url)
  const drivers = await fetch(self.href, { headers: { "x-from": "upstream" } })
  const body = await drivers.text()
  let late = "none"
  try {
    await fetch(new URL("/api/upstream/slow", request.url), { signal: AbortSignal.timeout(50) })
    late = "answered"
  } catch (error) {
    late = error instanceof Error ? `${error.name}: ${error.message}` : "other"
  }
  let closed = "none"
  try {
    await fetch("http://127.0.0.1:1/")
  } catch (error) {
    closed = error instanceof Error ? `${error.name}: ${error.message}` : "other"
  }
  return Response.json({ status: drivers.status, ok: drivers.ok, type: drivers.headers.get("content-type"), body, late, closed })
}
