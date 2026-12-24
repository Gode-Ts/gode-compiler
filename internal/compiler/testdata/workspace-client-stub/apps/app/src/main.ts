// A program that is not a Next.js app (a job) imports a module that has
// client components: they are functions, which it does not render.
import { describe, pages } from "@pz/ui"

export function main(): void {
  console.log(describe(), typeof pages.home)
}
