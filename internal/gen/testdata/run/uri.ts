// encodeURIComponent, encodeURI, decodeURIComponent and decodeURI, with
// URIError on malformed escapes; array patterns with defaults and rest.

function tryDecode(s: string): string {
  try {
    return decodeURIComponent(s)
  } catch (e) {
    return "error: " + (e as Error).message
  }
}
export function main(): void {
  const s = "a b&c=d/é?ü#😀'()*!~-_."
  console.log(encodeURIComponent(s))
  console.log(encodeURI("http://x.io/a b/ü?q=1&r=a b#frag"))
  console.log(decodeURIComponent(encodeURIComponent(s)) === s, decodeURIComponent("%E2%82%AC%20%3D"))
  console.log(decodeURI("%E2%82%AC%20%3D%2F%23"), decodeURIComponent("%2F%23"))
  console.log(["%", "%zz", "%E2%82", "%C0%AF", "%ED%A0%80", "ok%41"].map(tryDecode))
  const [first, ...rest] = "a,b,c,d".split(",")
  const [x = 5, , z = 0] = [1, 2]
  const [, ...tail] = [1, 2, 3]
  console.log(first, rest, x, z, tail)
}
