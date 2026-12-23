import { Money } from "./ui/Money";

export default function Page() {
  return (
    <main>
      <Money cents={123456} rate={0.456} />
    </main>
  );
}
