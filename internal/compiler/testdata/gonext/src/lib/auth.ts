// Handlers made by a function, as an auth library's are.
import { NextResponse } from "next/server"

interface AuthHandlers {
  readonly GET: (request: Request) => Promise<Response>
  readonly POST: (request: Request) => Promise<Response>
}

function makeAuth(name: string): { readonly handlers: AuthHandlers } {
  return {
    handlers: {
      GET: async (request: Request) => NextResponse.json({ provider: name, method: request.method }),
      POST: async (request: Request) => {
        const form = await request.formData()
        return NextResponse.json({ provider: name, user: String(form.get("user") ?? "") })
      },
    },
  }
}

export const { handlers } = makeAuth("credentials")
