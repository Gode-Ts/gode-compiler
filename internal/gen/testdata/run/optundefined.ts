interface Input {
  readonly tenantId: string
  readonly recipientUserId?: string | null
  readonly channel?: string
  readonly payload?: Record<string, unknown>
}

type Data = {
  tenantId: string
  recipientUserId?: string | null
  channel?: string
  payload?: Record<string, unknown> | undefined
}

function toEntity(d: Data): Input {
  return d
}

export async function main(): Promise<void> {
  const a = toEntity({ tenantId: "t1", payload: { k: 1 } })
  const b = toEntity({ tenantId: "t2", recipientUserId: "u9", channel: "push" })
  console.log(JSON.stringify(a), JSON.stringify(b), a.payload === undefined, b.payload === undefined)
}
