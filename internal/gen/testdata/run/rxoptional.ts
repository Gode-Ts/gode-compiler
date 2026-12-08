// An optional parameter of a replace callback: undefined when its group
// does not take part in the match.
export function main(): void {
  const s = "{{a}} {{ b | up }} {{c|x}}"
  const out = s.replace(/\{\{\s*(\w+)(?:\s*\|\s*(\w+))?\s*\}\}/g, (_m: string, name: string, filter?: string) => {
    switch (filter) {
      case undefined:
        return name
      case "up":
        return name.toUpperCase()
      default:
        return `${name}:${filter}`
    }
  })
  console.log(out)
  console.log("a1 b c3".replace(/([a-z])(\d)?/g, (m: string, l: string, d?: string) => (d === undefined ? `[${l}]` : `<${l}${d}>`)))
}
