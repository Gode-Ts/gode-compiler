// Patterns Go's regexp cannot run, lookahead, lookbehind and
// backreferences, run on a backtracking matcher.
const show = (m: RegExpExecArray | null): RegExpExecArray | null => m
export function main(): void {
  for (const n of [0, 12, 999, 1000, 1234567, 9876543210]) console.log(String(n).replace(/\B(?=(\d{3})+(?!\d))/g, ","))
  const strong = /^(?=.*\d)(?=.*[a-z])(?=.*[A-Z]).{8,}$/
  console.log(["abc", "abcdefgh", "Abcdefg1", "ABCDEFG1", "aB3"].map((p) => strong.test(p)))
  console.log("cost $42.50, tax $3, -7 and 8".match(/(?<=\$)\d+(\.\d+)?/g), "a-1 b2 -3 44".match(/(?<!-)\b\d+/g))
  console.log("aabbcdd eff".match(/(\w)\1/g), show(/(?<q>['"]).*?\k<q>/.exec(`say "hi" and 'yo'`)))
  console.log(show(/<(\w+)>[^<]*<\/\1>/.exec("<a><b>x</b></a>")), /(a)\1/i.test("aA"), /(a)\1/.test("aA"))
  console.log("camelCaseStringXML".split(/(?=[A-Z])/), "one1two22three".split(/(?<=\d)(?=\D)/))
  console.log(show(/(?:(a)|b)+(?=$)/.exec("ab")), show(/(?<=(\d+))x/.exec("123x")), show(/(\d+)(?=px)/.exec("10em 20px")))
  console.log("abc".replace(/(?=b)/g, "-"), "abc".replace(/(?<=b)/g, "|"), "aaa".replace(/a(?!a)/g, "X"))
  console.log([..."x1 y22 z333".matchAll(/(?<l>[a-z])(?<d>\d+)(?=\s|$)/g)].map((m) => `${m.groups!.l}=${m.groups!.d}@${m.index}`))
  console.log("line1\nline2\nx".match(/^(?=l)\w+$/gm), show(/(?<!\p{Lu})\p{Ll}+/u.exec("ÉCOLE école")))
  console.log("Hello World".replace(/(?<first>\w+) (?<second>\w+)/, "$<second> $<first>"), "2024-03-05".replace(/(\d+)-(\d+)-(\d+)/, "$3/$2/$1"))
  console.log("abab abba".match(/\b(\w)(\w)\2\1\b/g), "tic-tac-tic".match(/(tic|tac)-(?!\1)(tic|tac)/)?.slice(1))
  const word = ["b", "x"].join("")
  console.log("ab xb axb".replace(new RegExp(`(?<=a)${word[0]}`, "g"), "B"), new RegExp("(\\w)\\1").test("hello"))
  console.log("price: 100USD 200EUR 300USD".match(/\d+(?=USD)/g), "foo.bar.baz".replace(/\.(?=[^.]*$)/, " -> "))
}
