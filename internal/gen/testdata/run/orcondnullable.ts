// A condition of a boolean or a boolean that may be missing, as
// if (failed || signal?.aborted): each tested as it is.
interface Signal {
  readonly aborted: boolean
}

function stop(failed: boolean, signal: Signal | undefined): string {
  if (failed || signal?.aborted) return "stop"
  return "go"
}

function both(id: string | null, signal: Signal | null): string {
  return !id || signal?.aborted ? "skip" : `run ${id}`
}

export function main(): void {
  console.log(stop(false, undefined), stop(true, undefined), stop(false, { aborted: true }), stop(false, { aborted: false }))
  console.log(both(null, null), both("r1", { aborted: true }), both("r2", null))
}
