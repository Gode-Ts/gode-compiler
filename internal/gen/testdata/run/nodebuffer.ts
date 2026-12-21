import { createHmac, randomBytes, timingSafeEqual } from "node:crypto"

function encodeJson(value: unknown): string {
  return Buffer.from(JSON.stringify(value)).toString("base64url")
}

function sign(payload: string, secret: string): string {
  return createHmac("sha256", secret).update(payload).digest("base64url")
}

function verify(token: string, secret: string): string {
  const [payload, signature] = token.split(".")
  const expected = sign(payload ?? "", secret)
  const signatureBuffer = Buffer.from(signature ?? "")
  const expectedBuffer: Buffer = Buffer.from(expected)
  if (signatureBuffer.length !== expectedBuffer.length || !timingSafeEqual(signatureBuffer, expectedBuffer)) {
    return "bad signature"
  }
  return Buffer.from(payload ?? "", "base64url").toString("utf8")
}

function compare(a: string, b: string): string {
  try {
    return String(timingSafeEqual(Buffer.from(a), Buffer.from(b)))
  } catch (error) {
    return error instanceof RangeError ? `RangeError: ${error.message}` : "other"
  }
}

function hexOf(s: string, enc: string): string {
  return Buffer.from(s, enc as BufferEncoding).toString("hex")
}

export async function main(): Promise<void> {
  const token = `${encodeJson({ sub: "d-1", tenant: "uy", n: "ñ€😀" })}.${sign(encodeJson({ sub: "d-1", tenant: "uy", n: "ñ€😀" }), "s3cret")}`
  console.log(token)
  console.log(verify(token, "s3cret"))
  console.log(verify(token, "other"))
  console.log(compare("abc", "abc"), compare("abc", "abd"), compare("a", "ab"))
  const cases = [
    { s: "aGVsbG8", e: "base64url" },
    { s: "aGV sbG8=", e: "base64" },
    { s: "a-b_", e: "base64" },
    { s: "aGVsbG8==xyz", e: "base64" },
    { s: "11zz22", e: "hex" },
    { s: "abc", e: "hex" },
    { s: "ñé€", e: "latin1" },
    { s: "ñé€😀", e: "utf8" },
    { s: "a", e: "base64" },
  ]
  for (const { s, e } of cases) {
    console.log(JSON.stringify(s), e, hexOf(s, e), Buffer.from(s, e as BufferEncoding).length)
  }
  console.log(Buffer.byteLength("ñ€😀"), Buffer.byteLength("aGVsbG8", "base64url"))
  console.log(Buffer.from("/2HiggA=", "base64").toString("utf8").split("").map((c) => c.charCodeAt(0).toString(16)).join(","))
  console.log(Buffer.from("€😀").toString("latin1").split("").map((c) => c.charCodeAt(0).toString(16)).join(","), Buffer.from("hola").toString("base64"), Buffer.from("hola").toString())
  const r = randomBytes(16)
  console.log(r.length, r.toString("hex").length, randomBytes(9).toString("base64url").length)
}
