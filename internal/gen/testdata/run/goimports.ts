import { ToUpper, Repeat, Fields, Join, Cut, Contains } from "go:strings"
import { EncodeToString } from "go:encoding/hex"
import { Sum256 } from "go:crypto/sha256"
import { Atoi, Itoa, Quote } from "go:strconv"
import { Pi, Sqrt, MaxInt32 } from "go:math"
import { Date, UTC, Time, Duration, Second, Unix } from "go:time"
import { Base } from "go:path"
import { NewReplacer, Replacer, Builder } from "go:strings"
import { Itoa as itoa } from "go:strconv"

export function main(): void {
  console.log(ToUpper("hola gode"), Repeat("ab", 3))
  const parts = Fields("  a b   c ")
  console.log(parts.length, Join(parts, "-"), Contains("gonext", "next"))
  console.log(EncodeToString(Sum256("abc")).slice(0, 16))
  console.log(Itoa(42) + "!", Quote("x\"y"), Sqrt(2), Pi, MaxInt32)
  try {
    console.log(Atoi("12") + 1)
    console.log(Atoi("zz"))
  } catch (e) {
    console.log("error:", (e as Error).message)
  }
  const t: Time = Date(2024, 3, 15, 10, 30, 0, 0, UTC)
  console.log(t.Format("2006-01-02 15:04"), t.Year(), t.Weekday())
  const later = t.Add(90 * Second)
  console.log(later.Format("15:04:05"), later.Sub(t) / Second, later.After(t))
  console.log(Unix(0, 0).UTC().Year(), Base("/a/b/c.txt"))
  const [k, v, found] = Cut("key=value", "=")
  console.log(k, v, found)
  const r: Replacer = NewReplacer("<", "&lt;", ">", "&gt;")
  console.log(r.Replace("<b>hi</b>"))
  const parts2 = ["x", "y"]
  console.log(Join([...parts2, itoa(7)], ","))
}
