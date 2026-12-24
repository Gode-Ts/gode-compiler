import { Console, type ConsoleProps } from "./console"

export function ChatPage({
  title,
  refs,
}: {
  title?: ConsoleProps["title"]
  refs: ConsoleProps["messages"][number]["refs"]
}) {
  return (
    <section>
      <h1>{title ?? "Chat"}</h1>
      <p>{refs.join(",")}</p>
      <Console title={title} messages={[{ id: "m1", refs: [...refs] }]} />
    </section>
  )
}
