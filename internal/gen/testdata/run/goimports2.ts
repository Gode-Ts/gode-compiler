import { Builder } from "go:strings"
import { NewWriter } from "go:encoding/csv"
import { EscapeString } from "go:html"
import { Buffer } from "go:bytes"

export function main(): void {
  const b = new Builder()
  const w = NewWriter(b)
  w.Write(["id", "título"])
  w.Write(["1", "con, coma"])
  w.Write(["2", 'con "comillas"'])
  w.Flush()
  console.log(b.String())
  console.log(EscapeString("<a href='x'>&</a>"))
  const buf = new Buffer()
  buf.WriteString("hola ")
  buf.WriteString("buffer")
  console.log(buf.Len(), buf.String())
}
