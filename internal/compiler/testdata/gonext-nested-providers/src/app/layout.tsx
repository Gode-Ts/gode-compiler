import type { ReactNode } from "react";
import { renderDocument } from "./ui/document";

export default async function RootLayout({ children }: { children: ReactNode }) {
  return renderDocument(children);
}
