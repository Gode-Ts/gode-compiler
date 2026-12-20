package check

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// Node's process is TypeScript of its own, ProcessSource, added to the
// program when a file reads process: its env, argv, cwd(), exit(), and
// the listener budget packages set, through functions of the runtime.

// ProcessFile is the file process is added as.
const ProcessFile = "gode_process.ts"

// ProcessSource is the TypeScript of process.
const ProcessSource = `// process: what a program reads of Node's. Signals and events are not
// delivered: on() keeps no listener.
class __GodeProcess {
  env: Record<string, string | undefined>
  readonly argv: string[]
  readonly platform: string
  readonly arch: string
  readonly version: string
  readonly pid: number
  exitCode: number | undefined
  private maxListeners: number

  constructor() {
    const env: Record<string, string | undefined> = {}
    for (const kv of __godeProcessEnviron()) {
      const i = kv.indexOf("=")
      if (i > 0) {
        env[kv.slice(0, i)] = kv.slice(i + 1)
      }
    }
    this.env = env
    this.argv = __godeProcessArgv()
    this.platform = __godeProcessInfo("platform")
    this.arch = __godeProcessInfo("arch")
    this.version = __godeProcessInfo("version")
    this.pid = Number(__godeProcessInfo("pid"))
    this.exitCode = undefined
    this.maxListeners = 10
  }

  cwd(): string {
    return __godeProcessInfo("cwd")
  }

  exit(code?: number): void {
    __godeProcessExit(code ?? this.exitCode ?? 0)
  }

  uptime(): number {
    return __godeProcessUptime()
  }

  getMaxListeners(): number {
    return this.maxListeners
  }

  setMaxListeners(n: number): __GodeProcess {
    this.maxListeners = n
    return this
  }

  on(event: string, listener: (...args: unknown[]) => unknown): __GodeProcess {
    return this
  }

  once(event: string, listener: (...args: unknown[]) => unknown): __GodeProcess {
    return this
  }

  off(event: string, listener: (...args: unknown[]) => unknown): __GodeProcess {
    return this
  }

  removeListener(event: string, listener: (...args: unknown[]) => unknown): __GodeProcess {
    return this
  }

  listenerCount(event: string): number {
    return 0
  }

  emitWarning(warning: unknown): void {
    console.error("Warning:", warning instanceof Error ? warning.message : String(warning))
  }
}

export const process: __GodeProcess = new __GodeProcess()
`

var processIntrinsics = map[string][]*Type{
	"__godeProcessEnviron": {},
	"__godeProcessArgv":    {},
	"__godeProcessInfo":    {String},
	"__godeProcessExit":    {Number},
	"__godeProcessUptime":  {},
}

func (c *Checker) processCall(e *syntax.CallExpr, name string) *Type {
	params := processIntrinsics[name]
	if len(e.Args) != len(params) {
		c.errorf(e.Pos, "GODE_TYPE_002", "%s takes %d arguments", name, len(params))
		c.args(e.Args)
		return Invalid
	}
	for i, a := range e.Args {
		c.want(a, c.expr(a, params[i]), params[i])
	}
	switch name {
	case "__godeProcessEnviron", "__godeProcessArgv":
		return ArrayOf(String)
	case "__godeProcessInfo":
		return String
	case "__godeProcessUptime":
		return Number
	}
	return Void
}

// ReadsProcess reports whether a file reads process, which no file
// declares.
func ReadsProcess(files []*syntax.File) bool {
	for _, f := range files {
		if f == nil {
			continue
		}
		for _, st := range f.Stmts {
			if v, ok := st.(*syntax.VarStmt); ok && v.Name == "process" {
				return false
			}
		}
		for _, fd := range f.Funcs {
			if fd.Name == "process" {
				return false
			}
		}
		for _, imp := range f.Imports {
			for i, n := range imp.Names {
				if n == "process" || (i < len(imp.Locals) && imp.Locals[i] == "process") {
					return false
				}
			}
			if imp.Default == "process" || imp.Namespace == "process" {
				return false
			}
		}
	}
	found := false
	for _, f := range files {
		if f == nil || found {
			continue
		}
		syntax.Walk(f, func(x any) bool {
			if id, ok := x.(*syntax.Ident); ok && id.Name == "process" {
				found = true
			}
			return !found
		})
	}
	return found
}
