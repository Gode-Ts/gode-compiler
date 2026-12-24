// x?.y === "lit" holds: x is there, as TypeScript reads it; so does
// "lit" !== x?.y fail.
type Body = {
  data?: { id?: string; status?: string; message?: string };
  kind?: { tag: "a" | "b"; n: number };
};

function describe(data: Body): string {
  if (data.data?.status === "error") {
    return `error: ${data.data.message ?? "no message"}`;
  }
  if ("ok" !== data.data?.status) {
    return `not ok: ${data.data?.id ?? "none"}`;
  }
  return `ok ${data.data.id ?? "?"}`;
}

function count(b: Body): number {
  if (b.kind?.n === 3) {
    return b.kind.n * 10;
  }
  return -1;
}

export function main(): void {
  console.log(describe({ data: { status: "error", message: "boom" } }));
  console.log(describe({ data: { status: "error" } }));
  console.log(describe({ data: { status: "ok", id: "x1" } }));
  console.log(describe({}));
  console.log(count({ kind: { tag: "a", n: 3 } }), count({}));
}
