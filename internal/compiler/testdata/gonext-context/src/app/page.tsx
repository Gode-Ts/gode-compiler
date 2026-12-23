import { Panel } from "./ui/panel";
import { NeedsToast } from "./ui/toast";
import { Logo } from "./ui/logo";
import { NoteForm } from "./ui/note-form";

export default function Home() {
  return (
    <div>
      <Logo />
      <NeedsToast name="home" />
      <Panel title="Panel" />
      <NoteForm />
    </div>
  );
}
