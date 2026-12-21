const locales: string[] = ["en","en-US","en-GB","en-IN","en-CA","en-AU","es","es-ES","es-AR","es-MX","es-CL","es-CO","es-US","es-PE","es-UY","es-VE","es-EC","es-BO","es-PY","es-CR","es-DO","es-GT","es-PR","es-SV","es-HN","es-NI","es-PA","es-CU","pt","pt-BR","pt-PT","de","de-DE","de-AT","de-CH","fr","fr-FR","fr-CA","fr-CH","it","it-IT","nl","nl-NL","ru","uk","pl","sv","nb","da","fi","cs","tr","ja","zh","zh-CN","ko","hi","hi-IN","id","ca","ro","hu","el","he","ar"]
const codes: string[] = ["ARS","AUD","BOB","BRL","CAD","CHF","CLP","CNY","COP","CRC","CUP","CZK","DKK","DOP","EUR","GBP","GTQ","HNL","ILS","INR","JPY","KRW","MXN","NIO","NOK","PAB","PEN","PLN","PYG","RUB","SEK","TRY","USD","UYU","VES","ZAR"]

export async function main(): Promise<void> {
  for (const loc of locales) {
    const row: string[] = []
    for (const code of codes) {
      const f = new Intl.NumberFormat(loc, { style: "currency", currency: code })
      row.push(f.format(1234.5) + "|" + f.format(-7))
    }
    console.log(loc, row.join(" "))
  }
}
