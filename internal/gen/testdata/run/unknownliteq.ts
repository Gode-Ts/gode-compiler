interface RuntimeContract {
  id?: string
  basePath?: string
  runtimeMode?: "local" | "remote"
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value)
}

function read(candidate: unknown): RuntimeContract | undefined {
  if (!isRecord(candidate)) {
    return undefined
  }
  return {
    ...(typeof candidate.id === "string" ? { id: candidate.id } : {}),
    ...(typeof candidate.basePath === "string" ? { basePath: candidate.basePath } : {}),
    ...(candidate.runtimeMode === "local" || candidate.runtimeMode === "remote"
      ? { runtimeMode: candidate.runtimeMode }
      : {}),
  }
}

function level(v: unknown): "low" | "high" | "none" {
  if (v === "low" || v === "high") {
    return v
  }
  return "none"
}

export async function main(): Promise<void> {
  const parse = (s: string): unknown => JSON.parse(s)
  console.log(JSON.stringify(read(parse('{"id":"admin","basePath":"/admin","runtimeMode":"remote"}'))))
  console.log(JSON.stringify(read(parse('{"id":"x","runtimeMode":"other"}'))))
  console.log(JSON.stringify(read(parse('{"runtimeMode":"local","basePath":3}'))))
  console.log(JSON.stringify(read(parse("[1]"))))
  console.log(level(parse('"low"')), level(parse('"high"')), level(parse("5")), level(parse('"mid"')))
}
