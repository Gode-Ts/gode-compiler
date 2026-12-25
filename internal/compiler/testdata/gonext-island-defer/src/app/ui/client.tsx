"use client";

import { createContext, useContext, type ReactNode } from "react";
import { useSearchParams } from "next/navigation";

const Toasts = createContext<string | null>(null);

export function ToastProvider({ children }: { children: ReactNode }) {
  return <Toasts.Provider value="listo">{children}</Toasts.Provider>;
}

export function NeedsToast({ name }: { name: string }) {
  const label = useContext(Toasts);
  if (label === null) {
    // Rendered alone it takes its time, to throw.
    const end = Date.now() + 400;
    while (Date.now() < end) {}
    throw new Error("NeedsToast must be used within a <ToastProvider>");
  }
  return (
    <p className="needs">
      {name}: {label}
    </p>
  );
}

// Maybe throws for ?fail=1, of the URL it renders with.
export function Maybe({ label }: { label: string }) {
  const params = useSearchParams();
  if (params.get("fail") === "1") {
    throw new Error("Maybe failed: " + label);
  }
  return <p className="maybe">{label} {params.get("n")}</p>;
}
