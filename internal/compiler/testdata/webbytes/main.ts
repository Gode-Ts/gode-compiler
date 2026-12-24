// bytes[i] of a Uint8Array: the byte, undefined past the end, as a file
// signature check reads it.
const signatures: ReadonlyArray<{ readonly mimeType: string; readonly matches: (bytes: Uint8Array) => boolean }> = [
  { matches: (b) => b[0] === 0x89 && b[1] === 0x50 && b[2] === 0x4e && b[3] === 0x47, mimeType: "image/png" },
  { matches: (b) => b[0] === 0xff && b[1] === 0xd8 && b[2] === 0xff, mimeType: "image/jpeg" },
]

function sniff(bytes: Uint8Array): string {
  return signatures.find((s) => s.matches(bytes))?.mimeType ?? "unknown"
}

export function main(): void {
  const png = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d])
  const jpeg = new Uint8Array([0xff, 0xd8, 0xff])
  const short = new Uint8Array([0xff])
  console.log(sniff(png), sniff(jpeg), sniff(short), png[4], short[3], new TextEncoder().encode("é")[1])
}
