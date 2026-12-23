// rec?.k and rec?.[k] of a Record that may be undefined, with ?? and
// without, and async () => undefined as a Promise<void> function.
interface Ride {
  readonly id: string
}

export interface NotificationPort {
  notifyNewRide(ride: Ride): Promise<void>
  notifyStatus(ride: Ride, status: string): Promise<void>
}

export const noopNotifications: NotificationPort = {
  notifyNewRide: async () => undefined,
  notifyStatus: async () => undefined,
}

interface HandlerContext {
  readonly params?: Record<string, string>
}

function handle(context: HandlerContext): string {
  const driverId = context.params?.driverId ?? ""
  const other = context.params?.["other"] ?? "none"
  const raw = context.params?.["driverId"]
  const direct = context.params?.driverId
  return driverId + "/" + other + "/" + (raw === undefined ? "u" : raw) + "/" + (direct ?? "-")
}

export async function main(): Promise<void> {
  await noopNotifications.notifyNewRide({ id: "r1" })
  await noopNotifications.notifyStatus({ id: "r1" }, "done")
  console.log(handle({ params: { driverId: "d1" } }), handle({}), handle({ params: { other: "o" } }))
}
