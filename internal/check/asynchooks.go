package check

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// node:async_hooks' AsyncLocalStorage is TypeScript of its own,
// AsyncHooksSource, added to the program when a file imports it. A store
// is kept in a frame the context of the async code run calls carries:
// what getStore reads, also from functions that are not async, as the
// frame of the code that holds the lock is the current one. Its calls
// take the lock for writing, so that one runs at a time.

// AsyncHooksModule is the module AsyncLocalStorage is imported from.
const AsyncHooksModule = "node:async_hooks"

// AsyncHooksFile is the file AsyncHooksSource is added as.
const AsyncHooksFile = "gode_async_hooks.ts"

// AsyncHooksSource is the TypeScript of AsyncLocalStorage.
const AsyncHooksSource = `// AsyncLocalStorage: a store for the async code run calls, which
// getStore reads; undefined outside of it.
export class AsyncLocalStorage<T> {
  private godeId: number

  constructor() {
    this.godeId = __godeAlsNew()
  }

  async run<R>(store: T, fn: () => Promise<R>): Promise<R> {
    const outer = __godeAlsEnter(this.godeId, store)
    try {
      return await fn()
    } finally {
      __godeAlsExit(outer)
    }
  }

  getStore(): T | undefined {
    return __godeAlsGet(this.godeId) as T | undefined
  }
}
`

var asyncHooksIntrinsics = map[string][]*Type{
	"__godeAlsNew":   {},
	"__godeAlsEnter": {Number, Unknown},
	"__godeAlsExit":  {Unknown},
	"__godeAlsGet":   {Number},
}

func (c *Checker) asyncHooksCall(e *syntax.CallExpr, name string) *Type {
	params := asyncHooksIntrinsics[name]
	if len(e.Args) != len(params) {
		c.errorf(e.Pos, "GODE_TYPE_002", "%s takes %d arguments", name, len(params))
		c.args(e.Args)
		return Invalid
	}
	for i, a := range e.Args {
		c.want(a, c.expr(a, params[i]), params[i])
	}
	if c.fn != nil {
		// The current frame is the lock holder's: one at a time.
		if c.fn.info != nil {
			c.fn.info.UsesModuleState = true
		}
		if c.fn.arrow != nil {
			c.fn.arrow.UsesModuleState = true
		}
	}
	switch name {
	case "__godeAlsNew":
		return Number
	case "__godeAlsEnter", "__godeAlsGet":
		return Unknown
	}
	return Void
}

// asyncHooksBind takes import { AsyncLocalStorage } from "node:async_hooks",
// which AsyncHooksSource declares.
func (c *Checker) asyncHooksBind(imp *syntax.Import) bool {
	if imp.Source != AsyncHooksModule && imp.Source != "async_hooks" {
		return false
	}
	if imp.Namespace != "" || imp.Default != "" {
		c.errorf(imp.Pos, "GODE_BIND_003", "gode supports node:async_hooks through its names, as import { AsyncLocalStorage } from \"node:async_hooks\"")
	}
	for i, name := range imp.Names {
		local := name
		if i < len(imp.Locals) {
			local = imp.Locals[i]
		}
		if name != "AsyncLocalStorage" || local != name {
			c.errorf(imp.Pos, "GODE_BIND_003", "node:async_hooks' %q is not supported; gode supports AsyncLocalStorage, by that name", name)
		}
	}
	return true
}
