import Counter from "./ui/Counter"
import { Box } from "./ui/Box"
import { Renders, Lucky, Stamp } from "./ui/Probe"
import { Notes } from "./ui/Notes"
import { saveNote, rate, signup } from "./actions"
import { SignupForm } from "./ui/SignupForm"

export default async function Page() {
  const items = ["go", "ts"]
  return (
    <main>
      <Counter initial={3} label="Clicks" tags={items} />
      <Box title="Caja">
        <p>Server <b>HTML</b></p>
      </Box>
      <Renders n={1} /><Renders n={2} /><Renders n={1} />
      <Lucky /><Stamp />
      <Notes title="Notas" save={saveNote} rate={rate.bind(null, 7)} />
      <SignupForm action={signup} />
    </main>
  )
}
