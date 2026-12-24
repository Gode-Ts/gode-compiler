import { NeedsToast } from "../../ui/providers";

export default async function Slow() {
  await new Promise((resolve) => setTimeout(resolve, 200));
  return (
    <div>
      <NeedsToast name="slow" />
    </div>
  );
}
