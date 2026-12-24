import type { ReactNode } from "react";
import { Shell } from "../ui/providers";

export default function AppLayout({ children }: { children: ReactNode }) {
  return <Shell tenant="Flota">{children}</Shell>;
}
