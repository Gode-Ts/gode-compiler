import type { ReactNode } from "react"

type Owner = { kind: "owner"; email: string; phone: string | null }
type Passenger = { kind: "passenger"; email: string; phone: string | null; rating: number }

function InfoItem({ label, value }: { label: string; value: ReactNode }) {
  return (
    <div>
      <b>{label}</b>
      <i>{value}</i>
    </div>
  )
}

function subjects(): Array<Owner | Passenger> {
  return [
    { kind: "owner", email: "a@x", phone: null },
    { kind: "passenger", email: "b@x", phone: "555", rating: 5 },
  ]
}

export default function Page() {
  return (
    <main>
      {subjects().map((subject) => (
        <section key={subject.email}>
          <InfoItem label="Email" value={subject.email} />
          <InfoItem label="Teléfono" value={subject.phone ?? "Sin teléfono"} />
        </section>
      ))}
    </main>
  )
}
