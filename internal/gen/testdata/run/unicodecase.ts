function normalizeQuery(value: string): string {
  return value.normalize("NFKC").trim().toLocaleLowerCase("es-UY")
}

export async function main(): Promise<void> {
  const samples = ["  Ｍｏｎｔｅｖｉｄｅｏ  ", "Ａｖ. １８ de Julio", "ﬁnca ½ km²", "Café\u0301 Ⅻ", "Pocitos ⑤", "ÅNGSTRÖM ㎞", "Ǆemal"]
  for (const s of samples) {
    const k = s.normalize("NFKD")
    console.log(JSON.stringify(normalizeQuery(s)), k.length, JSON.stringify(s.normalize("NFKC").toLocaleUpperCase("es")))
  }
  console.log("İstanbul".toLocaleLowerCase("en-US").length, "ß".toLocaleUpperCase("de"))
  for (const w of ["ΟΔΥΣΣΕΥΣ", "ΣΑΣ ΣΟΦΟΣ.", "Σ", "AΣ'", "ﬀ straße ǅ", "ŉ ΐ ᾳ", "Ꞔ Ꟁꟁ 𐲀 𞤀", "MOVITAXI Ñandú"]) {
    console.log(w.toLowerCase(), w.toUpperCase(), w.toLowerCase().length, w.toUpperCase().length)
  }
}
