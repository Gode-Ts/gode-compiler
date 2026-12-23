"use client";

const money = new Intl.NumberFormat("es-UY", { style: "currency", currency: "UYU", maximumFractionDigits: 0 });

export function Money({ cents, rate }: { cents: number; rate: number }) {
  const items = [
    money.format(cents / 100),
    new Intl.NumberFormat("es-UY", { style: "percent" }).format(rate),
    new Intl.NumberFormat("de-DE", { style: "currency", currency: "EUR" }).format(-1234.5),
    new Intl.NumberFormat("en-US", { minimumFractionDigits: 2 }).format(1234567.891),
    (98765.4321).toLocaleString("es-AR", { maximumFractionDigits: 1 }),
    money.format(0),
  ];
  return <p>{items.join(" | ")}</p>;
}
