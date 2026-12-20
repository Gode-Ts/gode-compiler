import { Card, Counter, Panel } from "@fx/ui"

export default function Home() {
  return (
    <main>
      <Panel title="Panel" start={2} />
      <Counter start={5} label="Directo" />
      <Card title="Hola" icon={<i>*</i>} data-variant="primary">
        <p>Server <b>HTML</b></p>
      </Card>
    </main>
  )
}
