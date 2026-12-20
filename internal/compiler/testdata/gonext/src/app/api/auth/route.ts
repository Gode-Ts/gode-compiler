import { handlers } from "@/lib/auth"

export const { GET, POST } = handlers

export const DELETE = async (request: Request) => new Response(null, { status: 204, headers: { "x-method": request.method } })
