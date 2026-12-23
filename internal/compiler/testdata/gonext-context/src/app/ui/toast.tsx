"use client";

import { createContext, useContext, type ReactNode } from "react";

const Toasts = createContext<string | null>(null);

export function ToastProvider({ label, children }: { label: string; children: ReactNode }) {
  return <Toasts.Provider value={label}>{children}</Toasts.Provider>;
}

export function NeedsToast({ name }: { name: string }) {
  const label = useContext(Toasts);
  if (label === null) {
    throw new Error("NeedsToast must be used within a <ToastProvider>");
  }
  return <p className="needs">{name}: {label}</p>;
}
