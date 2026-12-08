// normalize("NFC") and normalize("NFD"), as Node's ICU: decompositions,
// canonical order of marks, composition, Hangul.
function slugify(s: string): string {
  return s
    .toLowerCase()
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
}
const hex = (s: string): string => [...s].map((c) => c.codePointAt(0)!.toString(16)).join(" ")
export function main(): void {
  console.log(["Héllo Wörld!", "  Ça va? --- très bien  ", "TypeScript → Go", "Ñandú café"].map(slugify))
  const samples = ["é", "é", "ḉ", "ḉ", "ḉ", "á̖", "á̖", "Å", "Å", "한국어", "한", "ǖ", "ﬁ", "Ω", "ୋ", "q̣̇", "ệ"]
  for (const s of samples) console.log(hex(s), "|", hex(s.normalize("NFD")), "|", hex(s.normalize("NFC")), "|", hex(s.normalize()))
  console.log("Crème Brûlée".normalize("NFD").length, "Crème Brûlée".normalize("NFC").length)
}
