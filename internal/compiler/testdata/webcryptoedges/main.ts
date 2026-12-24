// Web Crypto's and base64's edges: errors as DOMExceptions, Uint32Array,
// getRandomValues giving the array back, ArrayBuffers and the digests.
function hex(bytes: Uint8Array): string {
  let out = ""
  for (const b of bytes) out += b.toString(16).padStart(2, "0")
  return out
}

function attempt(label: string, f: () => unknown): void {
  try {
    console.log(label, "ok", String(f()))
  } catch (e) {
    if (e instanceof DOMException) console.log(label, e.name, e.message)
    else if (e instanceof Error) console.log(label, "Error", e.message)
  }
}

export async function main(): Promise<void> {
  attempt("btoa wide", () => btoa("ñ✓"))
  attempt("btoa latin1", () => btoa("\u00ff\u00e9a"))
  attempt("atob short", () => atob("a"))
  attempt("atob char", () => atob("ab$c"))
  attempt("atob eq inside", () => atob("ab=c"))
  attempt("atob three eq", () => atob("a==="))
  attempt("atob spaces", () => atob(" YW Jj\nZA "))
  attempt("atob nopad", () => atob("YQ"))
  attempt("atob pad", () => JSON.stringify(atob("/w==")))
  attempt("quota", () => crypto.getRandomValues(new Uint8Array(65537)).length)

  const words = new Uint32Array([1, 2 ** 32 + 5, -1])
  const listed: number[] = []
  for (const w of words) listed.push(w)
  console.log(words.length, words.byteLength, listed.join(","), words[1], words[3])

  const bytes = new Uint8Array(16)
  const same = globalThis.crypto.getRandomValues(bytes)
  console.log(same === bytes, same.length)
  const big = crypto.getRandomValues(new Uint32Array(4))
  console.log(big.length, big[0] !== undefined)

  const data = new TextEncoder().encode("abc")
  for (const alg of ["SHA-1", "sha-256", "SHA-384", "SHA-512"]) {
    const d = await crypto.subtle.digest(alg, data)
    console.log(alg, d.byteLength, hex(new Uint8Array(d)).slice(0, 16))
  }
  const viaBuffer = await crypto.subtle.digest({ name: "SHA-256" }, data.buffer)
  console.log(hex(new Uint8Array(viaBuffer)).slice(0, 16), new Uint8Array(viaBuffer.slice(0, 2)).length)
  try {
    await crypto.subtle.digest("MD5", data)
  } catch (e) {
    if (e instanceof DOMException) console.log(e.name, e.message)
  }
  console.log(new Uint8Array([300, -1, 2.7]).join(","), new Uint8Array(new ArrayBuffer(3)).length)
}
