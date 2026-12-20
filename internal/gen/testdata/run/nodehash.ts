// node:crypto's createHash and createHmac: update chains, digest encodings,
// and the errors of an algorithm read at run time and of a second digest.
import { createHash, createHmac } from "node:crypto"

type Role = "admin" | "staff"

// As an admin's credential version: sha256 of a hash and a role.
function credentialVersion(input: { readonly passwordHash: string; readonly role: Role }): string {
  return createHash("sha256").update(input.passwordHash).update("\0").update(input.role).digest("base64url")
}

function sign(secret: string, payload: string): string {
  return createHmac("sha256", secret).update(payload).digest("hex")
}

export function main(): void {
  console.log(credentialVersion({ passwordHash: "h$1", role: "admin" }))
  console.log(sign("k", "ñandú ✓"))
  const h = createHash("SHA512")
  h.update("a")
  h.update("b")
  console.log(h.digest("base64").length, createHash("md5").update("").digest("hex"))
  console.log(createHash("sha1").update("x").digest("hex"), createHash("sha384").update("x").digest("base64url").slice(0, 10))
  try {
    h.digest("hex")
  } catch (e) {
    console.log("again:", e instanceof Error ? e.message : "?")
  }
  try {
    const alg = ["sha3-999"][0]
    createHash(alg)
  } catch (e) {
    console.log("bad:", e instanceof Error ? e.message : "?")
  }
}
