// How many event streams their clients gave up.
let cancelled = 0

export function cancelledStreams(): number {
  return cancelled
}

export function streamCancelled(): void {
  cancelled++
}
