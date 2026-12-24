// node:url and import.meta: the file: URL of a path, escaped as Node's
// pathToFileURL does, read back; import.meta of the entry module, the
// executable process.argv[1] names, and of another module, its file.
import { fileURLToPath, pathToFileURL } from "node:url";
import { describeHere, isEntry } from "./other.ts";

function isCliEntrypoint(metaUrl: string): boolean {
  const entrypoint = process.argv[1];
  return typeof entrypoint === "string" && metaUrl === pathToFileURL(entrypoint).href;
}

export function main(): void {
  const p = "/a b/c#d%e?f/[x]^|{y}\"<>`ñ@$&+,;=:!~*()'/z";
  const href = pathToFileURL(p).href;
  console.log(href);
  console.log(fileURLToPath(href) === p, fileURLToPath(new URL(href)) === p);
  console.log(pathToFileURL("/d/").href);
  console.log(pathToFileURL("rel/x").href.endsWith("/rel/x"));
  console.log("entry:", isCliEntrypoint(import.meta.url));
  console.log("other:", isEntry());
  console.log(describeHere());
  console.log(import.meta.filename === fileURLToPath(import.meta.url), import.meta.dirname.length > 0);
  try {
    fileURLToPath("https://example.com/x");
  } catch (e) {
    console.log("throws:", e instanceof TypeError);
  }
}
