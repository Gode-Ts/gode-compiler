"use client";

// What a client component finds rendered on the server, of each engine:
// no weak references, which need an event loop the server's has not; the
// program's Intl; URL, and the TypeError of one that is not.
export function Env({ base }: { base: string }) {
  let bad = "";
  try {
    new URL("no es una url");
  } catch (e) {
    bad = (e instanceof TypeError ? "TypeError " : "other ") + (e as Error).message;
  }
  const u = new URL("/viajes?id=7#mapa", base);
  const g = globalThis as unknown as Record<string, unknown>;
  const items = [
    typeof g.FinalizationRegistry,
    typeof g.WeakRef,
    typeof Intl.NumberFormat,
    (0.25).toLocaleString("es-UY", { style: "percent" }),
    u.href,
    u.searchParams.get("id") ?? "",
    bad,
  ];
  return <p>{items.join(" | ")}</p>;
}
