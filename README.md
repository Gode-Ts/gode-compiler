# Gode Compiler

`godec` compiles a strict backend-oriented TypeScript subset into idiomatic Go.

The first compiler version is intentionally not a general JavaScript runtime transpiler. It accepts explicit TypeScript types, validates a documented subset, and emits stable diagnostics for unsupported constructs.

## Commands

```bash
godec check ./src
godec compile ./src --out ./gen --package api
godec version
```

## How it compiles

`godec` parses with tree-sitter into a typed syntax tree (`internal/syntax`),
type-checks it (`internal/check`) and writes Go from the checked program
(`internal/gen`). Errors point at the TypeScript line and column.

gopress apps go through the same pipeline; `internal/check/gopress.go` and
`internal/gen/gopress.go` hold the gopress binding. It matches Node on
every case of gode-server's differential suite. `req.query.x`,
`req.headers.x` and `req.cookies.x` are `string | undefined`, as in
JavaScript, and routes with a single handler that does not use `next` take
gopress's fast path. `"compiler": "legacy"` in `gode.json` selects the
original single-pass gopress compiler (`internal/compiler/gopress.go`),
kept as a fallback for now.

Generated Go keeps TypeScript semantics where the languages differ:

- `number` is `float64`. Constant expressions fold with float64 arithmetic,
  so `0.1 + 0.2` and `7 / 2` give the JavaScript results. `%` is `math.Mod`.
- Numbers become strings as in JavaScript (`String(1e21)` is `1e+21`).
- `length`, `slice`, `indexOf` and the other string methods count UTF-16
  code units.
- Object types are Go struct pointers, so objects are shared by reference.
  Types declared with `declare type` are defined in Go and stay values.
- Optional fields and `T | null` are pointers (or nil-able Go types), with
  `json:",omitempty"` on optional fields. Checks such as `x !== null`,
  `if (!x) return` and `x ?? fallback` narrow them.
- `throw new Error(...)` and calls to functions that can throw become Go
  `error` results; `try`/`catch` catches them.
- `async` functions take a `context.Context` and return an error. Awaits run
  in order; `const [a, b] = await Promise.all([f(), g()])` runs the calls in
  an `errgroup`, unless they touch module state.
- Functions that read or write mutable module variables run under one lock,
  because requests run concurrently in Go but never in JavaScript.

Supported library surface: `String`, `Number`, `Boolean`, `parseInt`,
`parseFloat`, `isNaN`, `Math.*`, `JSON.stringify`, `console.*`,
`Date.now`, `Object.keys`/`values` on `Record<string, T>`, the common string
methods, and the common array methods (`map`, `filter`, `find`, `reduce`, ...)
with inline arrow callbacks.

Known difference: `Record<string, T>` is a Go map, so `Object.keys`,
`Object.values` and JSON list its keys sorted rather than in insertion
order.

Not supported yet: classes, generics, npm imports other than `gopress`,
`any`, union types other than `T | null`, `return` inside `try`, and
callbacks that await or throw.

## npm packages

A program can import pure JavaScript npm packages. Their types come from a
`declare module` block in a `.d.ts` file next to the sources:

```ts
// src/npm.d.ts
declare module "slugify" {
  export type Options = { lower?: boolean, strict?: boolean }
  export default function slugify(text: string, options?: Options): string
}
declare module "validator" {
  const validator: { isEmail(s: string): boolean }
  export default validator
}
```

```ts
import slugify from "slugify"
import validator from "validator"
```

`godec compile` bundles the imported packages from `node_modules` (next to
`gode.json`, or `--npm-root`) with esbuild into `gode_npm_bundle.js`, and
lists in `gode_npm.json` the Go module the build needs
([goja](https://github.com/dop251/goja), a JavaScript engine in Go). The
generated Go embeds the bundle and calls each function through a typed
wrapper: arguments and results cross as JSON-shaped values and are checked
against the declaration, so a package returning a number where the
declaration says string raises an error instead of corrupting data. A
JavaScript exception becomes an error that `try/catch` catches.

What a declaration can use: functions (`export function`,
`export default function`), objects with methods (`export const x: { m(): T }`),
and types made of primitives, arrays, records and plain objects. Functions
returning `Promise<T>` are awaited; their promise must settle without
timers or I/O.

Not supported yet: callbacks (functions as arguments), objects returned as
handles (such as a dayjs instance), packages that need Node built-in modules
(`fs`, `crypto`, ...), and calling an npm function inside a callback such as
`xs.map(...)`, because it can throw.

npm code runs in one JavaScript runtime, one call at a time, as in Node.
