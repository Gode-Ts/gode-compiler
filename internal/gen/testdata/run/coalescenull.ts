function iso(d: Date | null): string | undefined {
  return d?.toISOString();
}

export function main(): void {
  const a: string | null = null;
  const b: string | undefined = undefined;
  const d: Date | null = null;
  console.log(String(a), String(b));
  console.log(String(d?.toISOString() ?? null));
  console.log(String(iso(null) ?? null), `${iso(null) ?? null}`);
  const c = iso(null) ?? null;
  console.log(String(c), c === null);
}
