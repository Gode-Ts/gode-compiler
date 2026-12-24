package check

import (
	"strconv"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// node:url's pathToFileURL and fileURLToPath, and import.meta, are
// TypeScript of their own, NodeURLSource, added to the program when a
// file imports node:url or reads import.meta.
//
// A compiled program is one file, the executable, which process.argv[1]
// names (as Node's names the script it runs): import.meta of the entry
// module is of it, so that isCliEntrypoint(import.meta.url) holds there;
// of another module, of its source file.

// NodeURLModule is the module pathToFileURL is imported from.
const NodeURLModule = "node:url"

// NodeURLFile is the file NodeURLSource is added as.
const NodeURLFile = "gode_node_url.ts"

// NodeURLSource is the TypeScript of node:url and import.meta, for the
// program whose entry module is entry.
func NodeURLSource(entry string) string {
	return `// node:url: the file: URLs of paths, as Node's.
export function pathToFileURL(path: string): URL {
  let p = path
  if (!p.startsWith("/")) {
    const cwd = __godeProcessInfo("cwd")
    p = cwd.endsWith("/") ? cwd + p : cwd + "/" + p
  }
  const parts: string[] = []
  for (const seg of p.split("/")) {
    parts.push(encodeURIComponent(seg).replaceAll("%40", "@").replaceAll("%24", "$").replaceAll("%26", "&").replaceAll("%2B", "+").replaceAll("%2C", ",").replaceAll("%3B", ";").replaceAll("%3D", "=").replaceAll("%3A", ":").replaceAll("~", "%7E"))
  }
  return new URL("file://" + parts.join("/"))
}

export function fileURLToPath(url: string | URL): string {
  const u = typeof url === "string" ? new URL(url) : url
  if (u.protocol !== "file:") {
    throw new TypeError("The URL must be of scheme file")
  }
  return decodeURIComponent(u.pathname)
}

// import.meta of the module of file.
class __GodeImportMeta {
  readonly url: string
  readonly filename: string
  readonly dirname: string

  constructor(file: string) {
    const f = file === ` + strconv.Quote(entry) + ` ? __godeProcessArgv()[1] : file
    const i = f.lastIndexOf("/")
    this.filename = f
    this.dirname = i > 0 ? f.slice(0, i) : "/"
    this.url = pathToFileURL(f).href
  }
}

function __godeImportMeta(file: string): __GodeImportMeta {
  return new __GodeImportMeta(file)
}
`
}

// nodeURLNames are node:url's names gode supports.
var nodeURLNames = map[string]bool{"pathToFileURL": true, "fileURLToPath": true}

// nodeURLBind takes import { pathToFileURL } from "node:url", which
// NodeURLSource declares.
func (c *Checker) nodeURLBind(imp *syntax.Import) bool {
	if imp.Source != NodeURLModule && imp.Source != "url" {
		return false
	}
	if imp.Namespace != "" || imp.Default != "" {
		c.errorf(imp.Pos, "GODE_BIND_003", "gode supports node:url through its names, as import { pathToFileURL } from \"node:url\"")
	}
	for i, name := range imp.Names {
		local := name
		if i < len(imp.Locals) {
			local = imp.Locals[i]
		}
		if !nodeURLNames[name] || local != name {
			c.errorf(imp.Pos, "GODE_BIND_003", "node:url's %q is not supported; gode supports pathToFileURL and fileURLToPath, by those names", name)
		}
	}
	return true
}
