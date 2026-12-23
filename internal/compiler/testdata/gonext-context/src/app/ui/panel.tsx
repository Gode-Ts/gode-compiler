import { Where } from "./where";
import { NeedsToast } from "./toast";

// Panel renders client components without the request at hand, as a
// package's page function does.
export function Panel({ title }: { title: string }) {
  return (
    <section>
      <h2>{title}</h2>
      <Where />
      <NeedsToast name="panel" />
    </section>
  );
}
