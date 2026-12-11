function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}
async function Item({ n }: { n: number }) {
  await sleep(100)
  return <li>{n}</li>
}
function Group({ xs }: { xs: number[] }) {
  return <ul>{xs.map((n) => <Item key={n} n={n} />)}</ul>
}
export default async function Lista() {
  const groups = [[1, 2], [3, 4, 5]]
  return <div>{groups.map((g, i) => <Group key={i} xs={g} />)}</div>
}
