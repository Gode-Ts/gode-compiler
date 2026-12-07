// Built-in filter and find narrow their elements by a type guard.
function isText(v: unknown): v is string {
  return typeof v === "string"
}

interface Pet {
  name: string
}

export function main(): void {
  const raw: unknown[] = ["a", 1, "bc", true, 2.5]
  const texts = raw.filter(isText)
  console.log(texts.map((s) => s.toUpperCase()).join(","), texts.length)
  const nums = raw.filter((v): v is number => typeof v === "number")
  console.log(nums.reduce((a, b) => a + b, 0))
  const firstText = raw.find(isText)
  console.log(firstText !== undefined ? firstText.length : -1)
  const firstBool = raw.find((v): v is boolean => typeof v === "boolean")
  console.log(firstBool === true)
  const maybe: (number | null)[] = [1, null, 3]
  const present = maybe.filter((n): n is number => n !== null)
  console.log(present.reduce((a, b) => a + b, 0))
  const pets: (Pet | null)[] = [null, { name: "rex" }]
  const real = pets.filter((p): p is Pet => p !== null)
  const found = pets.find((p): p is Pet => p !== null)
  console.log(real[0].name, found !== undefined ? found.name : "none")
}
