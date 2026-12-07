// switch with fallthrough, grouped cases, default anywhere and break;
// do...while with continue; for...in over a record.

type Shape = "circle" | "square" | "triangle" | "line"

function sides(s: Shape): number {
  switch (s) {
    case "circle":
      return 0
    case "line":
    case "square":
      return s === "line" ? 1 : 4
    default:
      return 3
  }
}

function grade(score: number): string {
  let out = ""
  switch (true) {
    case score >= 90:
      out += "A"
      break
    case score >= 80:
      out += "B"
    case score >= 70:
      out += "+"
      break
    default:
      out = "F"
  }
  return out
}

function label(n: number | null): string {
  switch (n) {
    default:
      return "many"
    case null:
      return "none"
    case 1:
      return "one"
  }
}

function weird(n: number): string[] {
  const log: string[] = []
  for (let i = 0; i < 3; i++) {
    switch (n + i) {
      case 1:
        log.push("one")
        continue
      case 2:
        log.push("two")
        break
      case 3: {
        log.push("three")
      }
      case 4:
        log.push("four")
    }
    log.push("end" + i)
  }
  return log
}

export function main(): void {
  console.log(sides("circle"), sides("line"), sides("square"), sides("triangle"))
  console.log(grade(95), grade(85), grade(75), grade(10), label(null), label(1), label(7))
  console.log(weird(1).join(","))
  let i = 0
  let seen = ""
  do {
    i++
    if (i === 2) {
      continue
    }
    seen += i
  } while (i < 5)
  console.log(seen, i)
  let once = 0
  do {
    once++
  } while (false)
  console.log(once)
  const ages: Record<string, number> = { bo: 3, ana: 30, "2": 1 }
  const keys: string[] = []
  for (const k in ages) {
    keys.push(k + "=" + ages[k])
  }
  console.log(keys.join(" "))
}
