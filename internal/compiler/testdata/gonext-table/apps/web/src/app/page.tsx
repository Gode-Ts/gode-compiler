import { Table, TableCard } from "@fx/ui/table"
import { TableCell } from "@fx/ui"
import { Star } from "@fx/ui/icons"
import type { ComponentType } from "react"

// A server component given a client component as a value, which it
// renders: <Icon />, the browser's component.
function Stat({ icon: Icon, label }: { icon: ComponentType<{ className?: string }>; label: string }) {
  return (
    <p>
      <Icon className="t" />
      {label}
    </p>
  )
}

// Client components inside client components: one tree, which React
// renders, and the browser hydrates, at once. Star is an npm package's.
export default function Home() {
  return (
    <main>
      <Star className="s" />
      <Stat icon={Star} label="stat" />
      <TableCard.Root>
        <TableCard.Header title="Ventas &amp; más" icon={Star} />
        <Table>
          <Table.Row>
            <Table.Cell>uno</Table.Cell>
            <TableCell><b>dos</b> y tres</TableCell>
          </Table.Row>
        </Table>
      </TableCard.Root>
    </main>
  )
}
