// Objects whose keys start with a digit: { 0: x }, { "2fa": x }.
interface Steps {
  "1": string
  "2fa": boolean
}

function describe(steps: Steps): string {
  return `${steps["1"]} ${steps["2fa"]}`
}

export function main(): void {
  const steps: Steps = { "1": "login", "2fa": true }
  console.log(describe(steps))
  console.log(JSON.stringify(steps))
  const loose = { 0: "zero", 10: "ten" }
  console.log(loose["0"], loose["10"], JSON.stringify(loose))
  console.log(Object.keys(loose).join(","))
}
