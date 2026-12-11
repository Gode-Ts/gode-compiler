import Counter from "./ui/Counter"
import { Box } from "./ui/Box"

export default async function Page() {
  const items = ["go", "ts"]
  return (
    <main>
      <Counter initial={3} label="Clicks" tags={items} />
      <Box title="Caja">
        <p>Server <b>HTML</b></p>
      </Box>
    </main>
  )
}
