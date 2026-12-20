import { Counter, Panel } from "@fx/ui"

export default function Home() {
  return (
    <main>
      <Panel title="Panel" start={2} />
      <Counter start={5} label="Directo" />
    </main>
  )
}
