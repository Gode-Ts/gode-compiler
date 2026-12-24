import type {
  AnchorHTMLAttributes,
  ButtonHTMLAttributes,
  DetailedHTMLProps,
  FC,
  Key,
  ReactNode,
  TdHTMLAttributes,
} from "react"
import { renderToStaticMarkup } from "react-dom/server"

// React's element attribute types: a button's, a link's and a cell's
// props, spread on the element, and FC and Key.
interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  readonly label: string
}

function Button({ label, ...props }: ButtonProps) {
  return <button {...props}>{label}</button>
}

type LinkProps = DetailedHTMLProps<AnchorHTMLAttributes<HTMLAnchorElement>, HTMLAnchorElement> & {
  readonly children?: ReactNode
}

function Link({ children, ...props }: LinkProps) {
  return <a {...props}>{children}</a>
}

function Cell({ children, ...props }: TdHTMLAttributes<HTMLTableCellElement> & { readonly children?: ReactNode }) {
  return <td {...props}>{children}</td>
}

const Badge: FC<{ readonly text: string }> = ({ text }) => <span className="badge">{text}</span>

function keyed(id: Key): string {
  return `k-${id}`
}

export async function main(): Promise<void> {
  console.log(renderToStaticMarkup(<Button label="Guardar" type="submit" disabled />))
  console.log(renderToStaticMarkup(<Button label="Ir" className="btn" name="go" />))
  console.log(renderToStaticMarkup(<Link href="/a" target="_blank" rel="noopener">A</Link>))
  console.log(renderToStaticMarkup(<table><tbody><tr><Cell className="c" colSpan={2}>x</Cell></tr></tbody></table>))
  console.log(renderToStaticMarkup(<Badge text="nuevo" />), keyed(3), keyed("a"))
}
