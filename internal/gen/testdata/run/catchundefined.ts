let audits = 0

async function recordAudit(reason: string): Promise<void> {
  audits++
  if (reason === "") {
    throw new Error("empty reason")
  }
  console.log("audit:", reason)
}

async function approve(reason: string): Promise<string> {
  await recordAudit(reason).catch(() => undefined)
  return `approved after ${audits}`
}

export async function main(): Promise<void> {
  console.log(await approve("denied"))
  console.log(await approve(""))
}
