"use client";

import { createContext, useContext, type ReactNode } from "react";

const Theme = createContext<string | null>(null);
const Toasts = createContext<string | null>(null);

export function ThemeProvider({ theme, children }: { theme: string; children: ReactNode }) {
  return <Theme.Provider value={theme}>{children}</Theme.Provider>;
}

export function ToastProvider({ children }: { children: ReactNode }) {
  return <Toasts.Provider value="listo">{children}<div className="toaster" /></Toasts.Provider>;
}

export function Shell({ tenant, children }: { tenant: string; children: ReactNode }) {
  return <section className="shell"><h1>{tenant}</h1>{children}</section>;
}

export function NeedsToast({ name }: { name: string }) {
  const label = useContext(Toasts);
  const theme = useContext(Theme);
  if (label === null || theme === null) {
    throw new Error("NeedsToast must be used within a <ToastProvider>");
  }
  return <p className="needs">{name}: {label} {theme}</p>;
}
