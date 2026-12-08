// localeCompare as Node's ICU root collation: punctuation, digits, letters;
// accents, then case; numeric and sensitivity options.

const words = ["b", "a", "A", "á", "Á", "ä", "a b", "a_b", "a-b", "ab", "ae", "æ", "Æ", "AE", "ç", "cafe", "café", "cz", "e", "E", "é", "É", "éclair", "ezra",
  "Item1", "item10", "item2", "n", "ñ", "o", "ö", "ø", "oz", "resume", "Resume", "résumé", "ss", "ß", "x y", "z", "Zebra", "zebra", "10", "9", "#tag", "@me",
  "Ωmega", "ωmega", "日本", "żółw", "Łódź", "lodz", "œuvre", "oeuvre", "", " ", "1.5", "1,5", "Ärger", "Arger", "ärger"]

const pairs: [string, string][] = [["a", "b"], ["a", "A"], ["A", "a"], ["á", "a"], ["résumé", "Resume"], ["a", "a"], ["", "a"], ["ab", "a-b"]]

export function main(): void {
  console.log([...words].sort((a, b) => a.localeCompare(b)).join("|"))
  console.log([...words].sort((a, b) => b.localeCompare(a)).join("|"))
  console.log(pairs.map(([a, b]) => a.localeCompare(b)))
  const files = ["file10.txt", "file2.txt", "File1.txt", "file1.txt", "file02.txt", "file20b", "file20a"]
  console.log([...files].sort((a, b) => a.localeCompare(b, undefined, { numeric: true })))
  console.log([...files].sort((a, b) => a.localeCompare(b, "en", { numeric: true, sensitivity: "base" })))
  console.log("a".localeCompare("A", undefined, { sensitivity: "base" }), "a".localeCompare("á", "en", { sensitivity: "base" }),
    "a".localeCompare("á", undefined, { sensitivity: "accent" }), "a".localeCompare("A", undefined, { sensitivity: "accent" }),
    "a".localeCompare("A", undefined, { sensitivity: "case" }), "a".localeCompare("á", undefined, { sensitivity: "case" }))
  const people = [{ name: "Émile" }, { name: "Zoe" }, { name: "adam" }, { name: "Bob" }]
  people.sort((p, q) => p.name.localeCompare(q.name))
  console.log(people.map((p) => p.name).join(", "))
}
