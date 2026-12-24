"use client";

import { createContext, useContext, type ReactNode } from "react";

const Toasts = createContext<string | null>(null);

export function ToastProvider({ children }: { children: ReactNode }) {
  return <Toasts.Provider value="listo">{children}</Toasts.Provider>;
}

export function NeedsToast({ name }: { name: string }) {
  const label = useContext(Toasts);
  if (label === null) {
    throw new Error("NeedsToast must be used within a <ToastProvider>");
  }
  return <p className="needs">{name}: {label}</p>;
}

// Clock reads the time: each request renders it again.
export function Clock() {
  const label = useContext(Toasts);
  if (label === null) {
    throw new Error("Clock must be used within a <ToastProvider>");
  }
  return <p className="clock">{String(Date.now())}</p>;
}

// Busy keeps its runtime ms milliseconds.
export function Busy({ ms }: { ms: number }) {
  const end = Date.now() + ms;
  let spins = 0;
  while (Date.now() < end) {
    spins++;
  }
  return <p className="busy">{spins > 0 ? "ok" : "no"}</p>;
}
