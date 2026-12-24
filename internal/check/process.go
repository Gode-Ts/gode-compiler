package check

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// Node's process is TypeScript of its own, ProcessSource, added to the
// program when a file reads process: its env, argv, cwd(), exit(), and
// the listener budget packages set, through functions of the runtime.

// ProcessFile is the file process is added as.
const ProcessFile = "gode_process.ts"

// ProcessSource is the TypeScript of process.
const ProcessSource = `// process: what a program reads of Node's. Its listeners are called by
// emit(event, ...args), and those of a signal (SIGTERM, SIGINT, SIGHUP,
// SIGQUIT) when the process gets it, which then does not end it.
class __GodeProcessEntry {
  readonly listener: (...args: unknown[]) => unknown
  readonly once: boolean

  constructor(listener: (...args: unknown[]) => unknown, once: boolean) {
    this.listener = listener
    this.once = once
  }
}

// process.stdout and process.stderr: write(chunk) writes the text as it is.
class __GodeProcessStream {
  private fd: number

  constructor(fd: number) {
    this.fd = fd
  }

  write(chunk: string): boolean {
    __godeProcessWrite(this.fd, chunk)
    return true
  }
}

class __GodeProcess {
  env: Record<string, string | undefined>
  readonly argv: string[]
  readonly platform: string
  readonly arch: string
  readonly version: string
  readonly pid: number
  exitCode: number | undefined
  readonly stdout: __GodeProcessStream
  readonly stderr: __GodeProcessStream
  private maxListeners: number
  private listeners: Map<string, __GodeProcessEntry[]>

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
    this.stdout = new __GodeProcessStream(1)
    this.stderr = new __GodeProcessStream(2)
    this.maxListeners = 10
    this.listeners = new Map()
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
    return this.add(event, listener, false)
  }

  addListener(event: string, listener: (...args: unknown[]) => unknown): __GodeProcess {
    return this.add(event, listener, false)
  }

  once(event: string, listener: (...args: unknown[]) => unknown): __GodeProcess {
    return this.add(event, listener, true)
  }

  off(event: string, listener: (...args: unknown[]) => unknown): __GodeProcess {
    return this.removeListener(event, listener)
  }

  // The listener added last of those that are listener, as Node's.
  removeListener(event: string, listener: (...args: unknown[]) => unknown): __GodeProcess {
    const list = this.listeners.get(event)
    if (list === undefined) {
      return this
    }
    let at = -1
    for (let i = list.length - 1; i >= 0; i--) {
      if (list[i].listener === listener) {
        at = i
        break
      }
    }
    if (at < 0) {
      return this
    }
    const rest = list.slice(0, at).concat(list.slice(at + 1))
    if (rest.length === 0) {
      this.listeners.delete(event)
      __godeProcessSignal(event, false, () => {})
    } else {
      this.listeners.set(event, rest)
    }
    return this
  }

  removeAllListeners(event?: string): __GodeProcess {
    const events = event === undefined ? Array.from(this.listeners.keys()) : [event]
    for (const e of events) {
      this.listeners.delete(e)
      __godeProcessSignal(e, false, () => {})
    }
    return this
  }

  listenerCount(event: string): number {
    return this.listeners.get(event)?.length ?? 0
  }

  // Calls the listeners of event, in the order they were added; a once
  // listener is taken out before it is called.
  emit(event: string, ...args: unknown[]): boolean {
    const list = this.listeners.get(event)
    if (list === undefined || list.length === 0) {
      return false
    }
    const called = list.slice()
    for (const entry of called) {
      if (entry.once) {
        this.removeListener(event, entry.listener)
      }
    }
    for (const entry of called) {
      entry.listener(...args)
    }
    return true
  }

  private add(event: string, listener: (...args: unknown[]) => unknown, once: boolean): __GodeProcess {
    const list = this.listeners.get(event)
    if (list === undefined) {
      this.listeners.set(event, [new __GodeProcessEntry(listener, once)])
      __godeProcessSignal(event, true, () => {
        this.emit(event, event)
      })
    } else {
      this.listeners.set(event, list.concat([new __GodeProcessEntry(listener, once)]))
    }
    return this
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
	"__godeProcessWrite":   {Number, String},
	"__godeProcessSignal":  {String, Bool, {Kind: KFunc, Func: &Func{Result: Void}}},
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
