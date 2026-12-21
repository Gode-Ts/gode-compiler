interface Input {
  phone?: string | null
  name: string
  count: number
}

function clean(input: Input) {
  return {
    phone: input.phone?.trim() || null,
    name: input.name.trim() || null,
    count: input.count || null,
  }
}

function firstSegment(trace: string | null): string | null {
  return trace ? trace.split("/")[0] || null : null
}

export async function main(): Promise<void> {
  console.log(JSON.stringify(clean({ phone: "  099 ", name: "  ", count: 0 })))
  console.log(JSON.stringify(clean({ phone: null, name: " Ana ", count: 3 })))
  console.log(JSON.stringify(clean({ name: "x", count: NaN })))
  console.log(firstSegment("abc/def"), firstSegment("/def"), firstSegment(null))
  const values = ["a", "", " "].map((v) => v.trim() || null)
  console.log(JSON.stringify(values))
}
