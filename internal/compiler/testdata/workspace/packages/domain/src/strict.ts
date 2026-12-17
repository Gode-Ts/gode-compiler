// A second file of the package that imports what index.ts imports.
import { SlugError, slugify } from "tinyslug"

export function strictSlug(s: string): string {
  const slug = slugify(s)
  if (slug === "") {
    throw new Error(new SlugError(s).message)
  }
  return slug
}
