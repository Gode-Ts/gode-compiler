// Array literals of elements of different primitive types, or of null: of
// one type of them all; join writes null as "".
function allowHeaders(auth: boolean): string {
  return ["Content-Type", auth ? "Authorization" : null, "X-Tenant-Id"].filter(Boolean).join(", ")
}

function fingerprint(image: { bucket: string; objectKey: string; sizeBytes: number }): string {
  return [image.bucket, image.objectKey, image.sizeBytes].join("|")
}

export function main(): void {
  console.log(allowHeaders(true))
  console.log(allowHeaders(false))
  console.log(fingerprint({ bucket: "b", objectKey: "k/1.png", sizeBytes: 1024 }))
  const mixed = ["a", null, "c"]
  console.log(mixed.length, mixed.join("-"), JSON.stringify(mixed))
}
