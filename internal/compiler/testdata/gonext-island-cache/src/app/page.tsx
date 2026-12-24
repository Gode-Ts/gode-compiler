import { NeedsToast } from "./ui/client";

export default async function Home({ searchParams }: { searchParams: Promise<{ name?: string }> }) {
  const { name } = await searchParams;
  return (
    <div>
      <NeedsToast name={name ?? "nadie"} />
    </div>
  );
}
