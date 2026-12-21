interface Input {
  phone?: string | null
  photoUrl: string | null
  tags?: string[]
}

function clean(input: Input) {
  return {
    phone: input.phone?.trim() ? input.phone.trim() : null,
    photo: input.photoUrl?.trim() ? input.photoUrl.toUpperCase() : "none",
    first: input.tags?.join(",") ? input.tags[0] : "-",
    maybe: input.tags ? "t" : undefined,
    count: input.tags ? input.tags.length : null,
  }
}

function describe(name: string | undefined): string {
  if (name?.startsWith("dr")) {
    return name.slice(2)
  }
  return "?"
}

export async function main(): Promise<void> {
  console.log(JSON.stringify(clean({ phone: " 099 ", photoUrl: "a.png", tags: ["x", "y"] })))
  console.log(JSON.stringify(clean({ phone: "  ", photoUrl: null })))
  console.log(JSON.stringify(clean({ photoUrl: " ", tags: [] })))
  console.log(describe("drAna"), describe(undefined), describe("x"))
}
