import { corsOptions, ownerApi } from "@/lib/next-route"

export const GET = ownerApi("drivers.list")
export const OPTIONS = corsOptions("GET, OPTIONS")
