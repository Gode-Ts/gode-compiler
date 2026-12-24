import { pathToFileURL } from "node:url";

export function isEntry(): boolean {
  return import.meta.url === pathToFileURL(process.argv[1] ?? "").href;
}

export function describeHere(): string {
  return import.meta.url.endsWith("/other.ts") + " " + import.meta.filename.endsWith("/other.ts") + " " + (import.meta.dirname + "/other.ts" === import.meta.filename);
}
