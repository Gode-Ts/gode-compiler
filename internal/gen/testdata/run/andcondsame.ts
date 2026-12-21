interface Row {
  id: string
  bucket: string | null
  key: string | null
  contentType: string | null
}

interface Image {
  bucket: string
  key: string
  contentType: string
}

interface RecordOut {
  id: string
  image: Image | null
}

function toRecord(row: Row): RecordOut {
  return {
    id: row.id,
    image:
      row.bucket && row.key && row.contentType
        ? { bucket: row.bucket, key: row.key, contentType: row.contentType }
        : null,
  }
}

export async function main(): Promise<void> {
  console.log(JSON.stringify(toRecord({ id: "1", bucket: "b", key: "k", contentType: "image/png" })))
  console.log(JSON.stringify(toRecord({ id: "2", bucket: "b", key: null, contentType: "image/png" })))
  console.log(JSON.stringify(toRecord({ id: "3", bucket: "", key: "k", contentType: "x" })))
}
