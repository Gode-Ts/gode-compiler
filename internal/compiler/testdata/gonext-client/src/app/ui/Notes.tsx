"use client"

type NotesProps = {
  title: string
  save: (formData: FormData) => Promise<void>
  rate: (stars: number) => Promise<void>
}

export function Notes({ title, save, rate }: NotesProps) {
  return (
    <form action={save} className="notes">
      <h3>{title}</h3>
      <input name="note" />
      <button type="button" onClick={() => rate(5)}>{typeof save + " " + typeof rate}</button>
    </form>
  )
}
