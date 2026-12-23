import { describe, edit, params, run, steps, styles, timers } from "shimprobe"

export async function main(): Promise<void> {
  console.log(describe("http://localhost:3000/api/auth"))
  console.log(describe("https://Example.COM:443/a/b?q=1#h"))
  console.log(describe("../c?z=9", "https://user:pw@ex.com:8080/a/b/"))
  console.log(describe("/login", "http://127.0.0.1:3422"))
  console.log(describe("not a url"))
  console.log(params("?a=1&b=two%20words&a=3"))
  console.log(edit("http://localhost:3000"))
  for (const line of run()) {
    console.log(line)
  }
  for (const line of styles()) {
    console.log(line)
  }
  console.log(await steps(5))
  console.log(await timers())
}
