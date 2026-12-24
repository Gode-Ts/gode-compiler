import { Busy } from "../ui/client";

// visits is module state: the page holds the program's lock to count.
let visits = 0;

export default async function BusyPage() {
  await Promise.resolve();
  visits++;
  return (
    <div data-visits={visits > 0 ? "some" : "none"}>
      <Busy ms={500} />
    </div>
  );
}
