import { cancelledStreams } from "../eventos/state"

export async function GET(): Promise<Response> {
  return Response.json({ cancelled: cancelledStreams() })
}
