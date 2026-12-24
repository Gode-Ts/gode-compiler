// A property after a spread replaces the spread's, with its own type:
// { ...tab, content: message } of a tab whose content is null.
function message(label: string): string {
  return `Sin permiso para ${label}`
}

function select(selected: boolean, allowed: boolean) {
  const tab = {
    id: "antecedentes" as const,
    label: "Antecedentes",
    content: null,
  }
  if (!allowed) {
    return selected ? { ...tab, content: message(tab.label) } : null
  }
  return { ...tab, content: `${tab.label}: ok` }
}

export function main(): void {
  for (const [s, a] of [[true, false], [false, false], [true, true]] as const) {
    const t = select(s, a)
    console.log(t === null ? "none" : `${t.id} ${t.content.toUpperCase()}`)
  }
}
