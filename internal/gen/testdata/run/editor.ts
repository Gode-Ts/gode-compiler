// An editor document: commands, undo inverses, union spreads, callbacks.
// A tiny state machine + event bus + undo stack, in the style of an editor.
type Shape =
  | { kind: "rect"; x: number; y: number; w: number; h: number }
  | { kind: "circle"; x: number; y: number; r: number }
  | { kind: "text"; x: number; y: number; text: string; size?: number }

type Command =
  | { op: "add"; shape: Shape }
  | { op: "move"; id: number; dx: number; dy: number }
  | { op: "remove"; id: number }

class Emitter {
  private changed = new Map<number, (e: { count: number }) => void>()
  private seq = 0
  private errors: ((msg: string) => void)[] = []
  onChanged(fn: (e: { count: number }) => void): () => void {
    const id = this.seq++
    this.changed.set(id, fn)
    return () => { this.changed.delete(id) }
  }
  onError(fn: (msg: string) => void): void { this.errors.push(fn) }
  emit(name: "changed" | "error", count: number, msg: string): void {
    if (name === "changed") for (const fn of this.changed.values()) fn({ count })
    else for (const fn of this.errors) fn(msg)
  }
}

class Doc extends Emitter {
  private shapes = new Map<number, Shape>()
  private nextId = 1
  private undo: Command[][] = []

  apply(cmds: Command[]): void {
    const inverse: Command[] = []
    for (const c of cmds) {
      switch (c.op) {
        case "add": {
          const id = this.nextId++
          this.shapes.set(id, c.shape)
          inverse.unshift({ op: "remove", id })
          break
        }
        case "move": {
          const s = this.shapes.get(c.id)
          if (!s) { this.emit("error", 0, `no shape ${c.id}`); continue }
          this.shapes.set(c.id, { ...s, x: s.x + c.dx, y: s.y + c.dy })
          inverse.unshift({ op: "move", id: c.id, dx: -c.dx, dy: -c.dy })
          break
        }
        case "remove": {
          const s = this.shapes.get(c.id)
          if (!s) { this.emit("error", 0, `no shape ${c.id}`); continue }
          this.shapes.delete(c.id)
          inverse.unshift({ op: "add", shape: s })
          break
        }
      }
    }
    this.undo.push(inverse)
    this.emit("changed", this.shapes.size, "")
  }

  area(): number {
    let total = 0
    for (const s of this.shapes.values()) {
      switch (s.kind) {
        case "rect": total += s.w * s.h; break
        case "circle": total += Math.PI * s.r ** 2; break
        case "text": total += s.text.length * (s.size ?? 12); break
      }
    }
    return Math.round(total * 100) / 100
  }

  describe(): string[] {
    return [...this.shapes.entries()].map(([id, s]) => {
      const pos = `(${s.x},${s.y})`
      switch (s.kind) {
        case "rect": return `#${id} rect ${s.w}x${s.h} @ ${pos}`
        case "circle": return `#${id} circle r=${s.r} @ ${pos}`
        case "text": return `#${id} text ${JSON.stringify(s.text)} @ ${pos}`
      }
    })
  }
}

export function main(): void {
  const doc = new Doc()
  const log: string[] = []
  const off = doc.onChanged( (e) => log.push(`changed:${e.count}`))
  doc.onError( (msg) => log.push(`error:${msg}`))
  doc.apply([
    { op: "add", shape: { kind: "rect", x: 0, y: 0, w: 10, h: 5 } },
    { op: "add", shape: { kind: "circle", x: 3, y: 4, r: 2 } },
    { op: "add", shape: { kind: "text", x: 1, y: 1, text: "hi \"there\"" } },
  ])
  doc.apply([{ op: "move", id: 2, dx: 5, dy: -1 }, { op: "remove", id: 9 }])
  console.log(doc.describe().join("\n"))
  console.log("area", doc.area())
  off()
  doc.apply([{ op: "remove", id: 1 }])
  console.log(doc.describe(), log)
}
