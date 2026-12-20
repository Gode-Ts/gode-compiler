import { Table, TableCard } from "@fx/ui/table"
import { TableCell } from "@fx/ui"
import { Star } from "@fx/ui/icons"

// Client components inside client components: one tree, which React
// renders, and the browser hydrates, at once. Star is an npm package's.
export default function Home() {
  return (
    <main>
      <Star className="s" />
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
