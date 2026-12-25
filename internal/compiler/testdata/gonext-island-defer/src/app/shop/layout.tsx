import type { ReactNode } from "react";
import { ToastProvider } from "../ui/client";

export default function ShopLayout({ children }: { children: ReactNode }) {
  return <ToastProvider>{children}</ToastProvider>;
}
