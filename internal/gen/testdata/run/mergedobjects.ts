// A catalog of fields of different properties, as a form template's.
const catalog = [
  {
    key: "caidas",
    label: "Caídas previas",
    options: [],
    type: "boolean",
    config: { trueScore: 1, falseScore: 0 },
  },
  {
    key: "medicamentos",
    label: "Medicamentos",
    options: [
      { label: "Sedantes", score: 1, value: "sedantes" },
      { label: "Diuréticos", score: 1, value: "diureticos" },
    ],
    type: "multi",
    hint: "ninguno",
  },
  {
    key: "notas",
    label: "Notas",
    options: [],
    type: "text",
    hint: "libre",
  },
]

export function main(): void {
  for (const f of catalog) {
    const score = f.config ? f.config.trueScore : f.options.reduce((n, o) => n + o.score, 0)
    console.log(f.key, f.type, f.options.length, score, f.hint ?? "-")
  }
  console.log(JSON.stringify(catalog[1]), JSON.stringify(catalog[0].config))
  console.log(more())
}

// A property null in one and a string in another, set in each: string or null.
const notes = [
  { id: 1, note: null, tags: [] },
  { id: 2, note: "revisar", tags: ["a"] },
]

export function more(): string {
  return notes.map((n) => n.id + ":" + (n.note === null ? "null" : n.note) + ":" + n.tags.length).join(" ") + " " + JSON.stringify(notes)
}
