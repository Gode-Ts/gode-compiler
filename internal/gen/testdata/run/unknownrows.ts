// OR: [{ lockedUntil: null }, { lockedUntil: { lte: now } }] in a
// Record<string, unknown>: an array of unknowns, each of its own type.
function updateMany(input: { readonly where: Record<string, unknown>; readonly data: Record<string, unknown> }): string {
  return JSON.stringify(input)
}

export function main(): void {
  const now = new Date(0)
  console.log(
    updateMany({
      where: {
        status: { in: ["gap", "retryable"] },
        OR: [{ lockedUntil: null }, { lockedUntil: { lte: now } }],
      },
      data: { attempts: { increment: 1 } },
    }),
  )
}
