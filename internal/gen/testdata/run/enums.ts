// Enums: numeric with auto values, constant expressions and reverse names;
// string enums as types, values and records.

enum Level {
  Debug,
  Info,
  Warn = 5,
  Error,
}

enum Color {
  Red = "red",
  Green = "green",
  Blue = "blue",
}

enum Flag {
  None = 0,
  Read = 1 << 0,
  Write = 1 << 1,
  Exec = 1 << 2,
  All = Read | Write | Exec,
  Neg = -3,
  Next,
}

type Pixel = { color: Color; level: Level }

function describe(l: Level): string {
  switch (l) {
    case Level.Debug:
      return "debug"
    case Level.Warn:
    case Level.Error:
      return "bad: " + Level[l]
    default:
      return "other " + l
  }
}

function paint(c: Color): string {
  return c === Color.Red ? "warm" : "cool"
}

export function main(): void {
  console.log(Level.Debug, Level.Info, Level.Warn, Level.Error, Level[5], Level[6])
  console.log(Color.Green, Object.values(Color), Object.keys(Color))
  console.log(Flag.All, Flag.Exec, (Flag.Read | Flag.Write) & Flag.Write, Flag.Neg, Flag.Next)
  console.log([Level.Debug, Level.Warn, Level.Error, Level.Info].map(describe))
  const px: Pixel = { color: Color.Blue, level: Level.Info }
  console.log(px, paint(px.color), paint(Color.Red), JSON.stringify(px))
  const levels: Level[] = [Level.Error, Level.Debug]
  console.log(levels.sort((a, b) => a - b), levels.includes(Level.Debug))
}
