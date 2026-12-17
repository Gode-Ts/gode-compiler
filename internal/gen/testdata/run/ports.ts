// A port and its adapter, as a hexagonal module writes them: the adapter's
// methods throw (as a database's do), and the service that holds the port
// catches what they throw.

class StoreError extends Error {
  constructor(message: string) {
    super(message)
    this.name = "StoreError"
  }
}

interface NoteStore {
  get(id: number): string
  put(id: number, text: string): void
  count(): number
}

class MapStore implements NoteStore {
  private notes = new Map<number, string>()

  get(id: number): string {
    const note = this.notes.get(id)
    if (note === undefined) throw new StoreError(`no note ${id}`)
    return note
  }

  put(id: number, text: string): void {
    if (text === "") throw new StoreError("empty note")
    this.notes.set(id, text)
  }

  count(): number {
    return this.notes.size
  }
}

class Notes {
  constructor(private readonly store: NoteStore) {}

  save(id: number, text: string): string {
    try {
      this.store.put(id, text)
      return "saved " + id
    } catch (error) {
      return error instanceof StoreError ? "refused: " + error.message : "?"
    }
  }

  read(id: number): string {
    try {
      return this.store.get(id).toUpperCase()
    } catch (error) {
      return error instanceof Error ? error.name + ": " + error.message : "?"
    }
  }

  total(): number {
    return this.store.count()
  }
}

export function main(): void {
  const notes = new Notes(new MapStore())
  console.log(notes.save(1, "hola"), notes.save(2, ""), notes.save(3, "chau"))
  console.log(notes.read(1), notes.read(2), notes.read(3), notes.total())
  const store: NoteStore = new MapStore()
  try {
    store.get(9)
  } catch (error) {
    console.log("outside:", error instanceof StoreError, error instanceof Error ? error.message : "")
  }
}
