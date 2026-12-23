// An object of strings indexed by a key of a union of its keys, or a string.
const logoSizeClassName = {
  sm: "size-8",
  md: "size-9",
  lg: "size-12",
};

type Size = "sm" | "md" | "lg"

function cls(size: Size = "md"): string {
  return logoSizeClassName[size]
}

function opt({ size = "md" }: { size?: "sm" | "md" | "lg" }): string {
  return logoSizeClassName[size] + "!"
}

export function main(): void {
  console.log(cls(), cls("lg"), opt({}), opt({ size: "sm" }))
}
