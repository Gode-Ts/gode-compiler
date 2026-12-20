"use client"
import type { ReactNode } from "react"

// A table as UI libraries write one: components exported in a list, an
// object of components, and members set on a component.
const TableRoot = ({ children }: { children?: ReactNode }) => <table className="t">{children}</table>
const TableRow = ({ children }: { children?: ReactNode }) => <tr>{children}</tr>
const TableCell = ({ children }: { children?: ReactNode }) => <td>{children}</td>
const TableCardRoot = ({ children }: { children?: ReactNode }) => <div className="card">{children}</div>
const TableCardHeader = ({ title, icon: Icon }: { title: string; icon?: (props: { className?: string }) => ReactNode }) => (
  <h3>{Icon && <Icon className="i" />}{title}</h3>
)

const TableCard = {
  Root: TableCardRoot,
  Header: TableCardHeader,
}

const Table = TableRoot as typeof TableRoot & {
  Row: typeof TableRow
  Cell: typeof TableCell
}
Table.Row = TableRow
Table.Cell = TableCell

export { Table, TableCard, TableCell }
