// Web Crypto: random bytes into a Uint8Array and a Uint32Array, and a
// SHA-256 digest, read as base64url, as a reset token is made.
function toBase64Url(bytes: Uint8Array): string {
  let binary = ""
  for (const byte of bytes) {
    binary += String.fromCharCode(byte)
  }
  return globalThis.btoa(binary).replaceAll("+", "-").replaceAll("/", "_").replace(/=+$/u, "")
}

export function generateToken(): string {
  const buffer = new Uint8Array(32)
  globalThis.crypto.getRandomValues(buffer)
  return toBase64Url(buffer)
}

export function secureRandomInt(maxExclusive: number): number {
  const safeMax = Number.isInteger(maxExclusive) && maxExclusive > 0 ? maxExclusive : 1
  const buffer = new Uint32Array(1)
  const maxUint32 = 0xffffffff
  const limit = maxUint32 - (maxUint32 % safeMax)
  let value = 0
  do {
    globalThis.crypto.getRandomValues(buffer)
    value = buffer[0] ?? 0
  } while (value >= limit)
  return value % safeMax
}

export async function hashToken(token: string): Promise<string> {
  const digest = await globalThis.crypto.subtle.digest("SHA-256", new TextEncoder().encode(token))
  return toBase64Url(new Uint8Array(digest))
}

export async function main(): Promise<void> {
  const token = generateToken()
  console.log(token.length, /^[A-Za-z0-9_-]+$/.test(token))
  const n = secureRandomInt(10)
  console.log(n >= 0 && n < 10, secureRandomInt(1))
  console.log(await hashToken("abc"))
  console.log(toBase64Url(new Uint8Array([0, 255, 128, 63])), btoa("hi"), atob("aGk="))
}
