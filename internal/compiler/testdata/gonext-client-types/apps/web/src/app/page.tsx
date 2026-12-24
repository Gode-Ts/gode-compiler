import { ChatPage, type ConsoleProps } from "@fx/chat"

const title: ConsoleProps["title"] = "Soporte"

export default function Home() {
  return (
    <main>
      <ChatPage title={title} refs={["a", "b"]} />
    </main>
  )
}
