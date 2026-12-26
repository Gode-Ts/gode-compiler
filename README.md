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
  `console.log` and `JSON.stringify` write the properties in the order
  the type declares them, which is JavaScript's order unless an object
  literal or JSON text gives them in another, or an optional property is
  set after the ones declared after it.
- `Exclude<L, "a">` and `Extract<L, "a">` of a union of literals `L`,
  which gode holds as the primitive it is of; of a union of objects, by
  their literal properties (`Extract<Context, { ok: true }>`, `Exclude<Shape,
  { kind: "circle" }>`): its members that have them, or not.
- `Partial<T>`, `Required<T>`, `Readonly<T>`, `Pick<T, "a" | "b">` and
  `Omit<T, "a">` of the program's object types (a `Pick` of a class, as
  `Pick<PrismaClient, "$queryRaw" | "user">`, is the class, whose
  instances have its methods); `interface B extends A,
  Pick<C, "x">` (generic ones too) has their properties, then its own
  (also when `A`, through the types of its properties, names `B`; an
  `interface B extends A {}` that adds nothing is `A`, so an `A` passes
  as a `B`),
  and its values are values of the first interface it extends, the same
  objects (Go embeds that struct): a `Person` passes as a `Named`, a
  `Person[]` as a new `Named[]` of the same objects, and setting a
  property through either is seen through the other;
  and `A & { extra: T }` of object types is one object type with the
  properties of each. A `Partial<T>` spreads into a `T` (`{ ...defaults, ...overrides }`)
  setting only the properties it has (nothing when it is `undefined`), an
  object of a wider type sets the properties `T` has, and
  `...(ok ? { a: 1 } : {})` sets `a` where `ok` holds, and `Object.assign({}, a, b)` is the
  new object `{ ...a, ...b }` (assigning into an existing object is not
  supported). `x ?? y` of a number and a string is a `number | string`.
- `a && b` and `a || b` of operands of different types are supported where
  they are only tested, as conditions (`if (cur && cur.length > 9)`,
  `while`, `!`, `?:`): each operand is tested as JavaScript does. So is
  `a && b` of operands of one type, as `row.bucket && row.key ? ... : null`
  of strings that may be null, and `a || b` of which one may be null, as
  `if (failed || signal?.aborted)`. `where?.status !== undefined` narrows
  `where` too, and so does `where?.status === undefined` where it fails,
  as in `where?.status === undefined || r.status === where.status`.
- Indexed access types read a property or a method of the program's
  classes, also before the class's members are declared:
  `NonNullable<Parameters<Client["ride"]["count"]>[0]>["where"]` is the
  type of the method's first parameter's `where`; of a Prisma client's
  delegate, it is the model's (whose `status` a function may return
  as `{ status?: NonNullable<Where>["status"] }`).
- A non-null assertion binds as in TypeScript: `1 - d!.getTime()` and
  `1 + m.get(k)! * 2` (tree-sitter's grammar reads them as `(1 - d)!...`;
  the parser puts the `!` back on its operand).
- `x?.y` tested as a condition narrows `x`, and `x.y`: after `if
  (!cfg?.port) return`, `cfg.port` is a number; `tracking?.ride.shareToken
  ? tracking.ride.shareToken : null` reads `tracking` there too. `m.groups` of a match
  narrows as a property does (`if (!m || !m.groups) continue`).
  `x?.kind === event.type`, of a value that is never undefined, narrows
  `x` where it holds, and so does `x?.status === "active"` (or `!==`
  where it fails), of a literal. So does a call: `phone?.trim() ? phone.trim() :
  null`. `cond ? x : null` keeps its null, which JSON writes, where
  `cond ? x : undefined` is left out.
- `K extends keyof T` and `T[K]` in the program's generic functions and
  methods: a call with a property's name, `prop(s, "size")` or
  `emit("saved", payload)`, makes an instance with `K` that name, where
  `obj[key]` reads that property and `Events[K]` is its type. `T["status"]`
  of an optional property is its type or `undefined`, and a property
  `status?: T["status"]` is optional of its type.
- `x[k](args)` of a class's instance, with `k` a string
  (`logger[level](msg)`): gode holds a union of string literals as a
  string, so the call is of whichever method of the class, or of those it
  extends, `k` names among those that take the arguments, all of which
  return one type; a key that names none throws a `TypeError`. The
  arguments are not arrow functions or spreads.
- `new Array<T>(n)` (its elements start at `T`'s zero value, which
  `fill` usually replaces) and `xs.fill(v, start?, end?)`.
- `Partial<Record<K, V>>` is the record: its keys may be missing already.
- An arrow whose body is an expression, given where a function returning
  nothing is expected, drops the value: `xs.forEach(({ x }) =>
  log.push(x))`.
- Unions told apart by a boolean, `type Result<T> = { ok: true; value: T }
  | { ok: false; error: string }`: `if (r.ok)`, `!r.ok`, `r.ok ===
  false` and `r.ok ? ... : ...` narrow `r`.
- Number literal types, negative ones too: `compare(a, b): -1 | 0 | 1`
  and a `direction: -1 | 1` parameter.
- Unions told apart by a number literal type, as versions of a contract
  (`{ contractVersion: 2; tenantId: string } | { sub: string;
  contractVersion?: 1 }`, also of `z.literal(2)`): `x.contractVersion ===
  2` and `!== 2` narrow `x` to the members whose version may be 2, or
  another (one of another literal, of any number, or optional), also
  where `x` is a `Result`'s value (`claims.value.contractVersion !== 2`).
- Unions of two object types told apart by a property one has and the
  other has not, or has as `undefined`, as Standard Schema's `{ value: T;
  issues?: undefined } | { issues: Issue[] }`: `if (r.issues)` (of an
  object or array property), `r.issues !== undefined` and their negations
  narrow `r`; `r.issues` reads `undefined` on the other member; an object
  literal is the member whose property it has. Of more members, each with
  a property only it has (`{ provide; useClass } | { provide; useFactory }
  | { provide; useValue }`), `"useValue" in p` narrows to the members
  that have it, or to the others; an optional property of type `never`
  (`exclude?: never`) is one a member has not.
- An object with more properties may be passed where an object type with
  fewer is expected (`update(input)` of a `Fence & { reason: string }`
  where a `Fence` is read), when the properties of one or the other are
  `readonly` (an interface's methods are), or are never set by the
  program (`enabled(row)` of a `Settings` where a `Pick<Settings,
  "cashEnabled" | "qrEnabled">` is read; `Object.assign(x, { a })` sets
  `a`, one of a source that is not an object literal any property, and a
  constructor's `this.origin = ...` sets a new object's, which is no
  write a copy misses), optional nested objects too: it is copied as the narrower
  type, which keeps only its own. So is a function's result: a `(ctx:
  Ctx) => { actorUserId: string; tenantId: string }` may be passed where
  a `(ctx: Ctx) => AuditContext | null` is read, a synchronous function
  of the same parameters whose result Go copies as the narrower type
  (one that is async or throws, or takes a rest parameter, is an error).
  A prop given a component in JSX (`<PlanList plans={plans} />` of
  records with more properties) is such a copy whatever properties the
  program sets, as the render reads it at once.
  So is the argument of a function of the program that only reads its
  parameter (`buildLookupKey(input)`): through its properties, a spread,
  or passed on to another that only reads it, never written nor kept.
  Where the function writes to its parameter (`input.origin = ...`) and
  the argument is of another type, which Go would pass as a copy the
  writes do not reach, gode reports an error instead.
  `x as T` reads such an object as `T`
  whatever its properties are (`rows as RideRow[]` of a query's rows,
  `row as PendingRow` of an interface that extends another): a copy of
  `T`'s properties, at every depth, so `JSON.stringify` and `Object.keys`
  of it see `T`'s only, and a write to it does not reach `x`.
- A class field set to a literal `as const` (`readonly version = 2 as
  const`) has the literal's type.
- A call of a generic function or method whose type parameter only an
  arrow's results tell takes it from the type the call is expected to
  give when that is a union or may be null: `return this.run(() => { ...
  return { status: "updated" } })` where a `Mutation` union is returned,
  or `... return null` where a `Row | null` is; so it does when that is an
  interface of data or an array of them (`return this.withClient(async
  (c) => rows.map((row) => ({ ... })))` where a `ResultAsync<readonly
  EarningView[], Error>` is returned).
- A getter in an object literal, `return { get isRunning() { return
  running }, start() { ... } }` of an interface with `readonly isRunning:
  boolean`: reading the property calls the getter each time, as in
  JavaScript. A copy of the object (`{ ...c }`, passing it as another
  object type) and `JSON.stringify` take what the getters give then. The
  property must be one the program does not set, of a named interface of
  the program (not of an interface it extends), and the getter must not be
  async or throw; setters are not supported.
- `{ message, ok: true } as Success<TData>`: an object literal asserted
  as a type may lack its properties, as TypeScript lets it; Go gives them
  their zero values. `Record<never, never>` is `{}`, an object of no
  properties, so `{ ok: true } & TData` of a `TData` that defaults to it
  is `{ ok: true }`. `...(x ?? {})` and `...(x || {})` are `...x`, which
  spreads nothing of undefined, also into a `Record` from one that may be
  undefined, a `Record` or an object (`{ ...input.where, status }` of a
  Prisma `where`). `JSON.stringify` leaves out a function a `Record<string,
  unknown>` holds, as JavaScript does.
- An object literal given for a generic interface of the program
  (`create({ schema, authorize: (credentials) => authenticate(credentials)
  })` of `create<C, U>(input: Input<C, U>)`) is typed as the object the
  interface stands for: its other properties (`schema: Schema<C>`) infer
  first and type the arrows' parameters, and the arrows' results infer
  the rest (`U` from `Promise<U>`).
- A type parameter inside an intersection infers from an object as
  TypeScript does: `{ ok: true } & TCtx` against `{ ok: true, tenantId,
  userId }` makes `TCtx` the object of the other properties, also as a
  member of a union parameter (`Ok<TCtx> | Fail | Result<TCtx, Error>`),
  where a member of `ok: false` does not match `ok: true`.
- `user as AppUser` of an object type (`User`, of optional properties)
  that `AppUser` is assignable to reads its properties as `AppUser`'s, as
  TypeScript lets a downcast: a copy, as `JSON.parse(text) as T` gives.
- `value as Payload` of a `Partial<Payload>` (also of an interface that
  extends another), after the code checked each property: a copy of
  the properties, a missing one's zero value.
- `PropertyKey` is `string | number` (gode has no symbols), also in
  unions with object types; `NonNullable<T>` is `T` without `null` and
  `undefined`.
- `x instanceof Promise`, of a `T | Promise<T>` such as a validator's
  result, is `false`: a promise the program holds is its settled value
  (`Promise<T>` is `T`).
- A property whose name is not a Go name, as `"~standard"`, keeps it in
  JSON and is a Go field of its letters and digits; one that starts with
  a digit, as `{ "2fa": true }` or `{ 0: x }`, is a field `X_2fa`.
- `new Map(xs.map((x) => [k, v]))` and `Object.fromEntries(...)`: the
  `[k, v]` a callback returns there is a pair, `[K, V]`. Returns of
  pairs that differ in an element that one of them has as `unknown`
  (`return [key, entry.toUpperCase()]` beside `return [key, entry]`) are
  pairs of an `unknown` there.
- A top-level `const` object of methods with their parameter and result
  types written may call them through its own name (`const Rules = {
  key(s: Scope): string {...}, closing(...): Scope[] { ... Rules.key(s)
  ... } }`), and a top-level `const` of a type written may be named by its
  own functions (`const providers: Registration[] = [{ useFactory: () =>
  run(h, { providers }) }]`).
- A `const` arrow with its parameter and result types written may call
  itself: `const visit = (n: string): string[] => ... visit(d) ...`. A
  function may use a `const` arrow of its block declared after it, as
  JavaScript lets it once the arrow is set (`const cleanup = () => {
  ... abortFromClient ... }; const abortFromClient = () => { cleanup() }`),
  when the arrow's parameters are typed and its result is written or it
  returns nothing: Go declares it first and sets it where it is.
- Timers: `setTimeout(f, ms)` and `setInterval(f, ms)` call `f` later, on
  its own, holding the module lock as a function that touches module
  state does (an `async` `f` lets go of it while it awaits), and give an
  id, a number, which `clearTimeout(id)` and `clearInterval(id)` cancel
  it by (`globalThis.setTimeout`, `globalThis.clearTimeout` and the
  others are these); `ReturnType<typeof setTimeout>` is that number. A program's
  `main` returns once the timers still set have fired, as Node runs until
  then. `NodeJS.Timeout` is that number too, of which `timeout.unref()`
  lets the program end without waiting for the timer (it still fires if
  the program runs then), `ref()` undoes it, `hasRef()` tells, and
  `refresh()` starts it again. Arguments for `f` after `ms` are not
  supported; an error an `async` `f` rejects with ends the program, as
  Node's unhandled rejection does.
- `m.get(k) ?? []` of a Set or Map is an empty one of its kind, which
  iterates as `[]` does (TypeScript lets the program only iterate it).
- Iterators driven by hand: `it.next()` on a generator or an iterator
  gives `{ value, done }` (after the last element, `value` reads as the
  zero value of its type rather than `undefined`), and
  `xs[Symbol.iterator]()` on arrays, Sets, Maps and iterators.
- Private methods and accessors, `#bump()` and `get #next()`.
- Unions of object types may be recursive, `type Tree = { kind: "leaf";
  v: number } | { kind: "pair"; l: Tree; r: Tree }`.
- Branded types, `type Id = string & { readonly __brand: unique symbol }`,
  are their primitive: the object type is there only for TypeScript, and
  `s as Id` gives an `Id`.
- A union that holds itself with JSON's kinds, `type Json = string |
  number | boolean | null | Json[] | { [k: string]: Json }` (directly or
  through an interface of `Json` values), is any JSON value: an `unknown`,
  narrowed as one (`typeof`, `Array.isArray`).
- Function types with a rest parameter, `Record<string, (...xs:
  number[]) => number>`: arrows given there may take the rest, `(...xs)
  => ...`, or name its first elements, `(a, b) => ...` (an element not
  passed reads as the zero value).
- `const f = rec[k]` or `xs[i]` of objects or functions, tested as `if
  (!f)`, may be undefined, as for comparisons with `undefined`.
- `ok ? n : "none"`, of two primitive types, is a union of them.
- `if (!session?.user?.id) return` leaves `session`, `session.user` and
  `session.user.id` not null, each part of the chain read as there.
- `const acc = []` of no type that a later `acc.push(x)` fills, as a
  loop does, is an array of the type of what the first push gives it, as
  TypeScript reads an array that grows.
- `[]` as a property of an object literal of no type (`Response.json({
  ok: true, suggestions: [] })`) is an empty array of unknowns, which
  infers no type parameter, as TypeScript's `never[]`. `[] as const`
  (`export const redirects = [] as const`, TypeScript's `readonly []`) is
  such an array too, which passes as an array of any type. `["web",
  "mobile"] as const` is an array of those values: `ids.filter(isEnabled)`
  and `for (const id of ids)` pass each where `(typeof ids)[number]` is
  read, and so does a string of the program's own unions of literals,
  which gode reads as strings (a Prisma client's enum field, `status:
  row.status`).
- `xs.filter(isClient)` of an `unknown[]`, `isClient` a guard to an object
  type, a Record or an array, reads each element kept as that type; an
  object of methods, as `{ $disconnect(): Promise<void> }`, of an instance
  of a class that has them, the same instance giving the same object.
  `"$disconnect" in value` and `value.$disconnect` of an `unknown` find
  such methods too.
- `v === "low"` of an `unknown`, a variable or a property
  (`candidate.runtimeMode === "local" || candidate.runtimeMode ===
  "remote"`), makes it that string where it holds, and `||` of such
  comparisons one of them: `"local" | "remote"`.
- `a || b` of two values that may be null, in a condition (`if (q.from ||
  q.to)`, `q.from || q.to ? ... : ...`), tests whether either is there;
  as a value of two strings or numbers that may be missing
  (`user.name?.trim() || user.email?.trim() || "Usuario"`) it is the right
  one where the left is missing or empty, of the right one's type.
- `<`, `<=`, `>` and `>=` on unions of primitives (`number | string`)
  compare as JavaScript does: two strings by their characters, anything
  else as numbers (`Number(s)`), false with NaN.
- A callback made by a call, `xs.sort(byKeys(f, g))`, is made once,
  before the method runs, as in JavaScript.
- `readonly T[]` and `ReadonlyArray<T>` are `T[]` everywhere (TypeScript
  has kept them from being changed).
- `throw` in the callback of a built-in method (`map`, `forEach`, `sort`,
  `replace` with a function, ...) raises the error from the method's
  call, to a `try` around it or out of the function, as a throwing call
  in such a callback already did.
- `const v = rec[k]` and `const x = xs[i]`, where the program compares the
  name with `undefined` or `null` (or uses it with `??`), are `T |
  undefined`: undefined when the key or index is not there.
- `xs[i] ?? fallback` on an array gives the fallback when `i` is not an
  index of `xs` (past its end, negative or fractional), as JavaScript
  reads such an element as undefined; `??` on a value that is never null,
  allowed as in TypeScript, is that value. `d?.toISOString() ?? null` is a
  `string | null`, which `String()` and a template write as `null`.
- Optional fields and `T | null` are pointers (or nil-able Go types), with
  `json:",omitempty"` on optional fields. `x?: T | undefined` is `x?: T`,
  and an object of one passes where the other is read. A property both
  optional and nullable, `x?: string | null`, does not tell `null` from
  missing yet: `{ x: null }` is written as `{}`, and `x === null` of it
  is reported. Checks such as `x !== null`,
  `if (!x) return` (or `break`, `continue`) and `x ?? fallback` narrow
  them, and so does the condition of `while` and `for` in the loop body:
  `for (let n = head; n !== null; n = n.next)`, `for (let k: string |
  undefined = end; k !== undefined; k = prev[k])` and `while (node !==
  null) { ...; node = node.next }`, where an assignment makes the name
  nullable again until the next check. Assignments narrow as in TypeScript:
  after `x = 1`, `x += 1`, or `if (!x) x = new Cache()` (also
  `if (x === undefined) { ...; x = v; ... }`), `x`, a name or a property
  path, is not null. `xs[i]` read as `T | undefined` is
  `undefined` past the end, as in JavaScript, and so is `xs[i]` read as a
  condition (`rows[0] ? rows[0].id : "none"`, `while (queue[i])`): false
  where `i` is not an index of `xs`.
- An interface that extends another with optional properties,
  `interface State extends Snapshot { pendingEvents?: ... }`, takes a
  value of the one it extends (`new Aggregate(snapshot)`): a copy, with
  the optional properties missing.
- A type the program declares with the name of one of the standard
  library's, as `interface Record { ... }` or `interface Event`, is the
  program's where it is written with the program's type parameters, as
  TypeScript reads it.
- Classes: fields (typed, or inferred from a literal initializer),
  parameter properties (`constructor(public x: number)`), `#private`
  fields, methods, getters and setters, static fields, methods and
  getters (`static #count`, `static get made()`),
  `readonly`, and `this`, which arrows inside methods capture. An
  instance is a Go struct pointer and its methods Go methods; the
  constructor runs the parameter properties, then the field initializers,
  then its body, and may throw. `console.log` writes `Point { x: 1 }`,
  with declared optional properties as `undefined`, and `JSON.stringify`
  leaves `#private` fields out. `x.constructor.name` is the name of the
  class `x` was made of, as is `new.target.name` in a constructor (a class
  of a workspace package keeps the name it is written with). An instance whose class has a `toString()` is
  written with it in template strings, concatenation, `String(x)` and
  `join`, the instance's own class's.
- Inheritance: `class B extends A`, `super(...)` (a statement of its own
  in the constructor; a class without a constructor passes its
  arguments on), `super.method()` and `super.getter`, overriding methods,
  getters and setters, abstract classes and methods, and `instanceof`,
  which narrows. A B is an A wherever one is expected; a call through an
  A runs the instance's own method, also from A's constructor. The Go
  struct of B embeds A's; `console.log` and `JSON.stringify` write an
  instance as the class it was made of, and `JSON.stringify` writes what
  its `toJSON()` returns, the instance's own, when its class has one. An override must keep the type
  of the member it overrides, and a class may declare an inherited
  property again only to give it another initializer. Classes can only
  extend classes of the program and `Error`, and a property read
  by A's constructor before B's initializer sets it is Go's zero value,
  not `undefined`.
- `class Circle implements Shape`: an instance passes as a `Shape` (and a
  `Circle[]` as a new `Shape[]`) as an object whose methods are bound to
  the instance, its own override when a class under it declares one, and
  whose properties are copies; `console.log` and `JSON.stringify` write
  the instance. Since they are copies, the properties `Shape` has must not
  be set once the instance is made (the compiler says where one is), and
  must not come from getters. A class passes only as interfaces it
  names, those with async methods included (`async save(r): Promise<Row>`
  for `save(r): Promise<Row>`), also when it is read from `unknown` (`dep
  as RowStore`, as a DI container gives it). Its methods may throw, as a
  repository over a database does: a service holding the interface as its
  port catches what they throw. A method may take parameters, or give a
  result, of other types of the same properties as the interface's
  (`purge(input: { tenantId: string })` for `purge(input:
  PurgeTenantDataInput)`): Go reads them as the method's, as of the
  structural ports below.
- An instance of a class also passes, by its shape, as an object type of
  the program that no class names in `implements`: a port of methods
  (`{ now(): Promise<number> }` of a class whose `now()` returns a number)
  or of properties holding them (`OutboxTransactionClient`, `{
  rideNotificationOutbox: { upsert(args: {...}): Promise<unknown> } }`, of
  a Prisma transaction client). Go makes the port's value of the instance:
  each method is called with the port's arguments read as the method's
  (an object of other properties, one that leaves out optional ones, a
  `Record` of none for an object of optional ones) and gives its result
  read as the port's, each property is the instance's, made the port's in
  turn, and an override in a class under it is the one called. What it
  reads are copies, of the properties the types name: an object the method
  returns with more properties than the port's type has them left out. A
  function the port's method is given is called with what the class's
  passes made the port's in turn (`$transaction(async (tx) => ...)`, `tx`
  the client made the port's transaction). `client as unknown as
  OutboxClient` makes the port's value too, of a client whose class does
  not name the port; a port that extends another (`interface Client
  extends Tx`) holds the other's methods too.
- `client as unknown as Port`, which TypeScript does not check, also
  makes the port's value of a port of looser types than the class's, as
  an app's adapters may declare Prisma's (`create(input: { data:
  Record<string, unknown> }): Promise<OutboxRow>` of a delegate whose
  `create` takes `{ data: IntegrationEventOutboxCreateInput }`): each
  argument and result whose types differ is read through its data (its
  JSON, as `as` reads one), an instance as the port's value in turn (the
  transaction client a `$transaction` passes), a function as one of the
  other's parameters and result, and a rest parameter the port does not
  pass gets none (`$queryRaw(query, ...values)` of a port's
  `$queryRaw(query)`). So does `transaction as Port` of an `unknown` that
  holds such an instance (`input.transaction as
  ProjectionTransaction`), a port of methods or of properties
  holding them, and of one whose class does not name a port read back
  from an `unknown`, the value keeps the instance. As with `as`, the
  copies hold the properties the types name, and a property both optional
  and nullable is written without its `null`.
- An object of instances, `{ acme: new Consumer(...), globex: new
  Consumer(...) } as const`, passes as a `Record<string, Port>` of a port
  their class implements, or one they pass as by their shape: each the
  port's value of its instance.
- `({ ...value, kind: "driver-lifecycle" as const })`, of a union of
  objects tagged by `kind`, is the member of that tag, also with `as
  const` on the tag.
- `ResultAsync<Summary, Error>` passes as `ResultAsync<RuntimeResult,
  Error>` of objects of the same properties (a class's `run()` whose
  result it infers, implementing a port's): its value, or its error, is
  copied as the other's. So does a `Result` held in a variable of the
  other, and a function returning one (`find: findInTransaction` as a
  port's `find`, of two modules' records), or an `async` one of such
  records, where the other function is expected.
- `f?.(x)`, `obj.onDone?.(x)` and `context.logger?.info?.(x)` call a
  function that may be undefined, of an object that may be too, giving
  `undefined` when either is; `console.log` writes a function kept in
  a property as `[Function: name]`. So does a property of what an
  expression gives, `state().resolveRouteById?.(id)`, the object read
  once.
- A function passes where one of the same parameters returning
  `unknown` is read (`() => Fields` as `() => unknown`), and one of no
  parameters, or of `unknown` ones, returning nothing where a listener
  `(...args: unknown[]) => unknown` is (it gives `undefined`); Go wraps
  it, once for each function, so `removeListener(event, f)` finds the
  listener `on(event, f)` added.
- Rest parameters (`...xs: T[]`) in functions, methods, constructors,
  generic functions (inferring `T` from the arguments) and arrows kept as
  values, written as Go variadic parameters. Calls pass arguments one by
  one or spread (`f(1, ...xs, 2)`); the callee always gets an array of its
  own, which it may push to. A function with a rest parameter can be
  passed where a function of fixed parameters is expected.
- A rest parameter of a tuple, `(...args: [string, number]) => R`, is the
  parameters of the tuple, `(a: string, b: number) => R`, and an arrow
  declaring one has `args`, the tuple, in its body; `f(...args)` of a
  tuple passes its elements. So generic wrappers of functions work:
  `wrap<TArgs extends unknown[], R>(fn: (...args: TArgs) => R)` infers
  `TArgs` as the tuple of `fn`'s parameters, `[]` included.
- Overload signatures before a function's implementation
  (`function f(x: number): T` ... `function f(x: number, y?: number): T
  { ... }`), and before a method's: TypeScript has checked the calls
  against them, and gode compiles the implementation.
- Default parameter values (`greeting = "Hello"`, `end = start + 5`,
  `opts: Options = { ... }`) in functions, methods, constructors and
  arrows kept as values: callers may leave the parameter out or pass
  `undefined`; the default, which may read earlier parameters, is
  evaluated on each call. The type comes from the annotation, a
  literal default, or the return type a function of the program declares
  (`pricing = pricingFor(service)`). Object literals' methods (`pad(text: string, width =
  6) { ... }`) are functions with defaults too, and so are callbacks whose
  parameter the expected type makes optional (`(text, times = 1) => ...`
  for `(text: string, times?: number) => string`). Callbacks given to
  methods otherwise, and parameters that may be null, cannot have
  defaults yet.
- Enums: `enum Level { Debug, Info, Warn = 5 }` (values counting up, or
  constant arithmetic on numbers and earlier members, as `1 << 2` or
  `Read | Write`) and `enum Color { Red = "red" }`. A member is its value,
  the enum as a type is `number` or `string`, `Level[n]` is the name of a
  value (`""` for none, where JavaScript gives undefined), and a string
  enum used as a value is a record of its members (`Object.values(Color)`).
- Bitwise operators `& | ^ ~ << >> >>>` and their assignments work on
  32-bit integers, as JavaScript converts numbers. `charCodeAt`,
  `codePointAt`, `String.fromCharCode` and `String.fromCodePoint` work on
  UTF-16 code units, as JavaScript strings are.
- Generic interfaces and type aliases (`interface Result<T> { value?: T }`,
  `type Pair<A, B> = { first: A; second: B }`) are a Go struct for each
  set of type arguments (`Result_T1`). A generic function whose type
  parameters only its result mentions, `fail<T>(e: string): Result<T>`,
  takes them from the type expected of the call. A type or class named
  as a function (`type Point` and `function point`) is `PointT` in Go.
- `findLast`, `findLastIndex` and `with(i, v)` on arrays; the Set
  methods of ES2025 (`union`, `intersection`, `difference`,
  `symmetricDifference`, `isSubsetOf`, `isSupersetOf`, `isDisjointFrom`);
  `Object.groupBy` (an object without a prototype, as Node writes it) and
  `Map.groupBy` with an inline arrow; `structuredClone` of data (objects,
  arrays, Maps, Sets, Dates, and `unknown` values, as JSON's; shared and
  circular references stay so among the copies; the copy is of the type
  the call is expected to give, so `structuredClone({ ...r, token: null
  })` can be stored as a record); `delete r[k]` of a Record and `delete o.p` of an optional
  property; `Object.freeze(x)`, which gives `x` without stopping later
  changes; `Object.is(a, b)` (`===`, but `NaN` is `NaN` and `-0` is not
  `0`); `Object.hasOwn(o, key)`; `Object.getPrototypeOf(x)`, to tell
  values apart by kind: it is `Object.prototype` of an object of data,
  and one of each class, of arrays, of dates and of an error's name, so
  `prototype === Object.prototype` is a plain-record check; `String.raw` templates; and `Object.assign(target, { a: x })`
  as a statement, of a name or a property path, with object literals.
- Tagged templates: ``tag`a${x}b` `` calls `tag(["a", "b"], x)`, the
  strings typed `TemplateStringsArray` (a `readonly string[]`), also with
  type arguments (``sql<Row[]>`SELECT ...` ``).
- `const { f } = await import("pkg")`, or `const m = await import("pkg")`
  and `m.f`: the module is imported with the program, as gode compiles
  it then, and its names are read where the code reads them; a module's
  effects run at start, not at the `import()`. So are the next modules,
  `await import("next/headers.js")` as `import("next/headers")`.
- Function expressions, `function name(...) { ... }` as a value (a
  factory's `return async function action(...) { ... }`), when they read
  no `this`, no `arguments` and not their own name: they are the arrow
  functions they behave as.
- `declare global { var x: T }` and `globalThis.x`, as a cache kept on the
  global object: the program's variable, which the file declaring it reads
  and sets. An `interface` or `type` there (`interface Window { ... }`, of
  browser code) is a type of the file.
- `globalThis as typeof globalThis & { [KEY]?: Registry }`, of `KEY` a
  `Symbol.for(...)` const, as a registry kept on the global object (`const
  g = globalThis as GlobalWithRegistry; g[KEY] ??= new Map()`): one object
  of the type for the process, whose `g[KEY]` the program reads and sets,
  holding the module lock. Two types that name one key are two objects.
- `{ ...s, x: v }` where `s` is a discriminated union (a name, a
  property path or an index): a copy of the member `s` holds, with
  properties every member requires, of one type, set; it keeps the
  union's type.
- Symbols: `Symbol("d")`, `Symbol.for(key)` (the registry's, the same
  for a key), `Symbol.keyFor`, `description`, `String(symbol)`, `typeof`,
  `===`; console.log writes `Symbol(d)` and JSON leaves them out, as Node
  does. A symbol is a property key of a class (see class types below),
  and `[Symbol.iterator]`.
- A class of the program as a value (`{ handler: OrderHandler }`,
  `typeof OrderHandler` as a type): it is passed, compared and has its
  `name`; console.log writes `[class OrderHandler extends Handler]` and
  JSON leaves it out. Static members are used on the class itself.
- Class types: `new (...args: any[]) => T` (`any` is read there as
  `unknown`), `abstract new (...) => T`, an object type of what only a
  class has (`{ readonly name: string; readonly prototype: object }`),
  and their intersections with properties keyed by a const symbol
  (`ProviderClass<T> & { readonly [metaKey]?: Meta }`). A class passes as
  one when its instances pass as `T` (as the class or an interface it
  `implements`), it takes what `new` passes, and it is not abstract but
  for `abstract new`. `new (...args: any[]) => any` is any class, its
  instance an `unknown`; a class held by a property, as
  `new config.PrismaClient({ datasourceUrl } as Record<string, unknown>)`,
  is made so too, a `Record` passed to options of an object type read as
  them. On a value of a class type: `new c(...args)` and
  `Reflect.construct(c, args)` make a `T` (the arguments read as the
  constructor's parameters; a constructor that throws, throws there),
  `c.name`, `c[metaKey]`, `===` (the same class, of any class type),
  `typeof c` (`"function"`), and `Object.defineProperty(c, metaKey, {
  value, configurable })`, which throws a `TypeError` for a key defined
  before, not configurable, as Node does. A class type may name static
  methods (`{ readonly name: string; render: (props: Props) => string }`,
  or `render?: unknown`): a class with them passes as one, and
  `page.render(props)` calls the class's own, its arguments read as its
  parameters' types (an async one is awaited). A class, or any value,
  held as `unknown` is read as such a type by a type guard (`typeof v ===
  "function" && "render" in v && typeof v.render === "function"`), or
  asserted as one (`value as ZentraPageClass`, an intersection of class
  types and properties); a class type asserts as another. A union of
  class types (`CommandClass | QueryClass`) is a class of either: the
  properties all of them have are as they have them, the others
  optional.
  Called as a function (`Reflect.apply(c, undefined, [props])`), a class
  throws Node's `TypeError`.
- Class decorators, as TypeScript's `experimentalDecorators`: `@d`,
  `@factory(options)` and several, on a class or `export class`. Each is
  a function that takes the class (a class type, as above) and returns
  nothing; the factories run in the order written, then the decorators,
  the last one first, once the class is made, before anything reads it.
  A factory may return a `ClassDecorator` (`return (target) =>
  defineMetadata(target, key, metadata)`), and the class, passed as an
  `object`, reads back what it was given under a symbol as `(target as
  Record<symbol, M | undefined>)[key]`: `undefined` for a class, or any
  other value, that has nothing there. A generic class whose type
  parameters all have defaults (`class UnitOfWork<TTx = Prisma.
  TransactionClient>`), decorated or used as a value (in a list of
  providers), is its instance of the defaults, as TypeScript, erasing
  them, has one class.
  Decorators of members (but Zentra's validation decorators and
  `@Transactional`, below) and
  parameters, and one that returns a class, are not supported yet. Node
  does not run decorators: the tests compare with `tsx`.
- Iterable classes: a generator method `*[Symbol.iterator]()` makes
  instances work in `for...of`, spreads, `Array.from` and `yield*`.
  `static { ... }` blocks run once the module's variables are set;
  `void 0` is `undefined`, and `void f()` runs `f` for what it does,
  its promise, if it gives one, not awaited: an async `f` runs until it
  first waits and the code after goes on while it does, as JavaScript
  runs it (`setInterval(() => void emit(), ms)`), and what it rejects with
  ends the program, as Node's unhandled rejection. The code of an async
  function lends it its lock, so `f` starts at once; synchronous code
  cannot, and `f` starts once that code returns. A function that may
  return at once or a promise (`start(controller): void | Promise<void>`)
  runs whole; `import("./types").T` is
  `T`; `for...of` over a string walks its code points.
- A folder's tests are not compiled with the program, as Next.js leaves
  them out of a build: `*.test.ts(x)`, `*.spec.ts(x)`, `*.e2e.ts`,
  `__tests__` and `__mocks__` folders, and the test runners' configs
  (`vitest.config.ts`, `jest.config.ts`, `playwright.config.ts`).
- `{ [key]: value }` in a `Record<string, T>` literal (a number key is
  written as a string), and without a type (`const data = { active,
  [field]: version }`), a `Record` of its values' type, or of `unknown`
  when they differ; `xs[i] = v` past the end of an array kept in a
  variable or property makes it longer, as in JavaScript (the elements
  between are zero values, not holes); `(groups[k] ??= []).push(x)` as a
  statement.
- `{ tab, [pageParam]: page }` where an object type is expected whose
  optional properties of the value's type the key may name, as
  `pageParam: "tripsPage" | "ratingsPage"` of `{ tab; tripsPage?:
  number; ratingsPage?: number }`: the property the key names at run
  time is set.
- Functions compare by identity: `f === g`, and `indexOf`/`includes` on
  arrays of functions, as for removing a listener.
- `xs.flat()` (or `flat(n)`, also of an array of tuples whose elements
  have one type or are primitives), `xs.flatMap(f)`, and `Object.fromEntries`
  of a Map, of `[key, value]` pairs or of an iterator of them. Template
  strings and `+` write a missing `T | null` as `null` and a missing
  `T | undefined` as `undefined`.
- Generic classes, `class Stack<T>`, `class Cache<K, V = number>`: each
  use with type arguments (`Stack<number>`, `new Stack<string>()`, or
  `new Box(5)` and `const s: Stack<Point> = new Stack()`, which tell
  them, also through a parameter of a generic type, `new
  Consumer(new Adapter())` of `constructor(port: Port<T>)` where `Adapter
  implements Port<Item>`) is a Go class of its own, `Stack_1`, as for generic functions;
  console.log shows it as `Stack`. They may refer to themselves
  (`next: ListNode<T> | null`). A class of the program may extend an
  instance of one (`class Products extends Store<Product>`), and a generic
  class may extend a class of the program, `Error` (`class JobError<T>
  extends AppError`) or an instance of another generic class (`class
  NamedHandler<T extends Named, R> extends Handler<T, R>`: each instance
  extends that instance). Its static members are the class's, once, as
  TypeScript has them (`ValidatedInput.create(schema, x)`, `Box.made`).
  What gode does not compile in a function's body, as a class declared
  there, is an error only where the function is checked: a generic
  function that is never called need not compile. Methods may be generic (`map<U>(f: (v: T) =>
  U): Box<U>`): each call makes an instance, as for generic functions,
  inferring `U` also from instances of generic classes. Methods may
  return `this`, the instance of their class, for chained calls. A
  generic function or class may have thousands of instances (a
  framework's handler runtime has one for each handler); one that calls
  itself with ever deeper types (`grow([x])` in `grow<T>(x: T)`) is an
  error.
- JavaScript's other errors, `RangeError`, `TypeError`, `SyntaxError`,
  `ReferenceError`, `EvalError` and `URIError`, can be made with `new`,
  thrown and told apart with `instanceof`; so can the errors the runtime
  throws: `JSON.parse` and `new RegExp` a `SyntaxError`,
  `decodeURIComponent` a `URIError`, `toISOString` of an invalid date a
  `RangeError`, `replaceAll` with a regular expression that is not
  global a `TypeError`.
- Error classes: `class HttpError extends Error` can be thrown, caught
  and told apart with `catch (e) { if (e instanceof HttpError) ... }`,
  which narrows `e` to read its own properties and methods; so does
  `error instanceof HttpError` (or `Error`, or `RangeError`) of an
  `unknown`, as strict TypeScript has a catch's error passed on, and so
  does a type guard (`isAppError(err): err is AppError`). Errors have
  `.message` and `.name` (`"Error"` until the class sets it), `.cause`
  (`new Error(msg, { cause })`, `super(msg, options)` with an
  `ErrorOptions`, `unknown`) and `.stack`, whose first line is Node's
  (`Name: message`, as they are when it is read; there are no frames),
  and `String(e)` and templates write `Name: message`. An instance is a Go
  `error`. `JSON.stringify` and `console.log` leave `message` out, and
  `name` unless the class sets it (`this.name = "NotFound"` in its
  constructor, or `name = "NotFound"` declared): then it is a property,
  written after those set before it, as in JavaScript; Node would write a stack trace for `console.log`. `err as AppError`
  reads a caught error or an `unknown` as the class (nothing if it is not
  one), and `err as { code?: string }` or `as Partial<AppError>`, a type
  of optional properties, as the properties of the instance it names, and
  an error's `message`, `name` and `cause`. Where `"summary" in error`
  holds, `error.summary` is the property of the subclasses that have it,
  an `unknown`; so of an `Error` (`"status" in result.error &&
  result.error.status === 404`), whose class tells at run time whether it
  has the property.
- Arrows and named functions kept as values (in variables, properties
  as `{ parse }`, Maps, parameters) may throw, directly or through what they call: the error leaves them as a
  Go panic, and each call of a function value recovers it as an error
  that `try`/`catch` and the caller's error result carry on, as for the
  callbacks of built-in methods. Calls of a function kept in a property,
  `r.check(v)`, or returned by an expression, `handlers.get(k)!(x)` or
  `(custom ?? fallback)(x)`, are supported, as is an arrow called where it
  is written, `(async () => { ... })()`, as `ResultAsync.fromPromise`
  takes it. Its parameters without a type take its arguments' types, as
  TypeScript reads them: `((o) => o.name)(state())`, and a number of
  `((a, b) => a * b)(3, 4)`. Where a type is expected of its call (a `return` of a
  function's result, or the promise of a `fromPromise` a function returns
  as its `ResultAsync<T, E>`), its returns are read as that type, as a
  typed callback's are: `{ activeRide: ride, drivers: [] }` beside
  `{ activeRide: null, drivers: list }`.
- Generic functions: `function first<T>(xs: T[]): T | undefined`. Each
  call infers the type arguments from its arguments (plain ones first,
  then object and array literals, then arrows, whose results may complete
  the inference) or takes them as written, `f<number>(...)`, and calls the
  instance for those types: a copy of the function checked and written
  with them, so a constraint such as `T extends { id: string }` lets the
  body read `x.id`; a property the constraint has optional and the type
  argument has not (`claims.iat` of `T extends { exp: number; iat?:
  number }`, called with claims of no `iat`) is `undefined` there. A type
  parameter given a value and `null` (`orFallback(save(id), null)` of
  `(promise: Promise<T>, fallback: T)`) is of both, `Rec | null`, as
  TypeScript joins them, and the `Promise<Rec>` passes as a `Promise<Rec
  | null>`. A type parameter that a parameter names but the
  arguments tell nothing of (`metaOf(target)` of a class type without
  its metadata) is its constraint, or `unknown`, as TypeScript infers;
  one only the result names must be written. A generic function taken as a value (`{ getMeta,
  first }`, as a package's index gathers its functions) is its instance
  for its defaults or constraints, or `unknown` for a type parameter that
  has none, as TypeScript erases it; when its body does not check at
  those types it can only be called.
- Checks narrow properties too: after `if (this.parent !== null)` or in
  `user.address ? user.address.city : ""`, `a.b` is not null until
  something assigns `a.b` or `a`.
- `a.localeCompare(b)` compares as Node does with ICU's root collation:
  punctuation, then digits, then letters, accents and then case breaking
  ties (`"a" < "A" < "á"`), with the options `numeric` and `sensitivity`;
  the locale is not used. The order is ICU's for Latin text; other
  scripts are ordered by code point.
- Generators: `function* range(a: number, b: number): Generator<number>`
  with `yield x` and `yield* xs` (an array, a Set or another iterator)
  as statements. Go runs the body on demand, with `iter.Pull`: it starts
  when the first value is asked for and stops at each `yield`, so an
  endless generator is fine; one left unfinished is stopped when nothing
  can reach it. A generator's type, written, is `Generator<T>`,
  `IterableIterator<T>` or `Iterable<T>`, and parameters of these types
  take iterators, arrays and Sets; methods may be generators too
  (`*values(): Generator<number>`, with `this`). Not yet: `yield` inside
  `try`, the value of a `yield`, generators that may throw, async
  generators.
- `[a, b] = [b, a + b]` computes every value before it sets any target;
  `let [a, b] = [0, 1]` declares each name with its value's type.
- Labeled loops: `break outer` and `continue outer` leave or go on with
  the loop named, through inner loops and switches (not out of a `try`
  block yet). `key in obj` asks a Record for a key, and an object for a
  property named by a string: there when required, when set if optional.
- `n.toLocaleString(locales?, options?)` and `new Intl.NumberFormat(locales?,
  options?)` with `format` write numbers as Node's ICU does: rounding the
  shortest decimal digits half away from zero, the locale's separators,
  grouping (including `es`'s from five digits and `en-IN`'s), minus sign,
  and percent and currency patterns, with the separators of amounts
  where a locale's differ (`de-AT`, `fr-CH`), for 36 currencies (those of
  the Americas, the euro, the pound, the yen, the yuan, the rupee and
  other common ones; another is written with its code). The options are
  `style` (decimal, percent, currency), `currency`, `minimum`/`maximum`
  `FractionDigits`, `SignificantDigits`, `minimumIntegerDigits` and
  `useGrouping`; one that may be `undefined`
  (`maximumFractionDigits: opts?.digits`) is left out when it is. The formats of 67 locales are read from ICU (English,
  Spanish of Spain and of each American country, Portuguese, German,
  French, Italian, Dutch, Nordic and Slavic languages, Japanese, Chinese,
  Korean, Hindi, Hebrew, Arabic and more); another locale is written as
  its language, or else as the default one. As in Node, the default is
  read from `LC_ALL`, `LC_MESSAGES` or `LANG`. An invalid locale tag does
  not throw a RangeError as in JavaScript.
- A function value passed to a built-in method (`xs.map(fmt.format)`,
  `xs.filter(isValid)` of a variable) is called with as many arguments as
  it takes.
- `encodeURIComponent`, `encodeURI`, `decodeURIComponent` and `decodeURI`
  work on UTF-8 as JavaScript does; decoding a malformed escape throws
  `URI malformed`.
- A generic function given a callback that returns a `Promise<T>`, as
  `this.read((db) => db.user.findMany())` of `read<T>(work: (db: Db) =>
  Promise<T>)`, or an object of such callbacks, as `paginate({ count: () =>
  ..., findMany: ({ skip, take }) => ... })`, infers `T` from what the
  callbacks resolve to; the arrows await the async calls they return. A
  callback that returns `null` in some branches and one type `T` in the
  others returns `T | null`.
- An object of more properties for a parameter that may be left out,
  whose type its default gives (`pricing = pricingFor(kind)`), is a copy
  of the parameter's type, as for one that may not.
- `Object.entries(events) as Array<[string, EntryDef]>`, of entries of
  more properties: each tuple copied as the other, its object of the
  type's properties.
- A type parameter that only `null` tells, as `T` of `logged<T>(run: () =>
  ResultAsync<T, E>)` given a `ResultAsync<null, E>` (in a class whose
  `TResult` is `null`), is `null`.
- An arrow may take fewer parameters than the function type expected of
  it (`(req) => ...` for `(req: Request, params: P) => Response`); so may
  a named function or a function value, and one returning a value where
  the type returns nothing. Such a function is wrapped once, so it stays
  the same function to `===` and `indexOf`. A function of parameters of
  `unknown` (or of a rest of `unknown[]`) passes as one of a rest of
  `unknown[]` returning `unknown`, as a provider's `useFactory:
  createClock` for `(...dependencies: readonly unknown[]) => unknown`:
  each parameter gets the argument at its place, `undefined` where there
  are fewer.
- A function kept in a Record is called as `handlers.save(x)`.
- `name.trim() || null` (of a string or a number) is `string | null`:
  null where the value is falsy, `""`, 0 or NaN.
- `unknown ?? d`, as `req.body.notes ?? ""`, gives `d` when the value is
  missing or null (it used to keep the value as it was).
- The files of a program import each other by name,
  `import { listTasks } from "./lib/db"`: they share one namespace, so an
  import may not rename a name, and a file has no default import. What a
  file declares and does not export is its own: two files may each keep a
  `getSecret`, a `const TTL`, an `interface Row` or a `class Cache` (whose
  `constructor.name` stays `Cache`); two files may not export one name. A type
  may be re-exported under another name (`export type { Ctx as
  TenantCtx } from "./ctx"`, also of a package): it is an alias of it.
  A package's file imports what another of its files re-exports from a
  third package; a name a package re-exports from another package of the
  workspace (`export { hashPassword } from "@w/contracts/password"`) is
  compiled from that one's sources, found where the re-exporting package
  depends on it; and a const of literals two of its files export
  (`routeIds`) is each file's own.
  `import * as ns from "./lib/db"` reads its names as `ns.listTasks`,
  `new ns.Store()`, `x instanceof ns.DbError` and `ns.Row` as a type, as
  long as `ns` is not used as a value of its own.
- `bigint`: literals (`2n`, `0xffn`, `1_000n`), `+ - * / % **`, the
  bitwise operators, `+=` and the others, comparisons (with numbers too),
  `===`, `-b`, `BigInt(n)` of a number, string or boolean, `Number(b)`,
  `String(b)`, `b.toString()`, templates, `typeof` (`"bigint"`) and
  `console.log` (`12n`). A division by zero, a negative exponent and
  `BigInt(1.5)` throw Node's `RangeError`, `BigInt("x")` its
  `SyntaxError`. Go holds one as a `math/big` integer.
- An object type of properties and an index signature,
  `{ name: string; [key: string]: string | number }`, is a
  `Record<string, string | number>`, as each property is one of the
  index's; of an index of `unknown` (`{ [key: string]: unknown; audience:
  Audience }`), it is the object of its properties, which keep their
  types, and other keys are not read (where a `Record<string, unknown>`
  or one `| null` is read, it is the `Record` of its properties), and so
  is an interface that extends `Record<string, unknown>`.
  `Partial<Pick<PrismaClient, "$queryRaw">>` of a class is an instance of
  it, and `typeof native?.$queryRaw === "function"` of a method of one is
  `"function"` where the instance is and `"undefined"` where it is not; a
  template literal type, `` `${N}.list` ``, is a `string`.
- An instantiation expression, `rows.map(toStored<TSnapshot>)`, is the
  instance of a generic function of those type arguments, as a value. A
  static method's `this` parameter, `static create<C extends typeof
  Entity>(this: C, ...)`, is not a parameter: `C` is the class it is called
  on, and `InstanceType<C>` what `new` makes of it.
- A module's object: `import("./api")` read as a value (not only as
  `const { f } = await import(...)`) and `typeof import("./api")` as a
  type are the object of the module's exports, its functions, classes,
  enums and variables (of a file of the program, or of a workspace
  package); `Pick<typeof import("./api"), "f">` and a lazy loader,
  `(): Promise<Api> => import("./api")`, too. A lazy facade, `export const
  f: Api["f"] = (...args) => import("./api").then(({ f }) => f(...args))`,
  is `export { f } from "./api"`, and `const [{ a }, { b }] = await
  Promise.all([import("./a"), import("./b")])` an `await import(...)` for
  each: gode compiles the modules with the program, which loads them as it
  starts. A non-async arrow annotated to return `Promise<T>` is async, as
  a function declared so is; `typeof VERSION` of a top-level const with a
  type, or a literal, is its type, as is `typeof subjectTypes` of a const
  of literals only (`{ employee: "employee" } as const`), so
  `(typeof subjectTypes)[keyof typeof subjectTypes]` is the union of its
  values. Such a const of literals is there for a schema or a function
  read before the module's other variables (`z.infer<typeof schema>`,
  `ReturnType<typeof f>`), and `z.literal(TOKEN_TYPE)` reads the literal
  of `const TOKEN_TYPE = "mobile" as const`. A function read before them,
  as a class's field typed `ReturnType<typeof createInbox<Sql>>` reads
  `createInbox` to infer its result, finds there too the module's other
  functions and variables it reads (`const SETTLED = new Set([...])`,
  `toError` passed as a value), each declared when it is first read. `typeof Registry.format` is
  the declared type of a class's static method (or of a static field
  with a type annotation; one without is an error), of the program or
  of another package, and the method may be used as a value of it
  (`options.format ?? Registry.format`). A type of `typeof` a const
  its value types (`const originalPost = auth.handlers.POST; type R =
  Parameters<typeof originalPost>[0]`) is read once the const is: when a
  function or variable first reads the type, its file's variables up to
  the const are declared, in order.
- `import("./types").Row` and `import("pkg").Box<T>` as types, and
  `export type * from "./types"`. Type arguments of a tagged template,
  ``db.$queryRaw<Row[]>`...` ``, may span lines.
- `process`: `process.env.NAME` (a `Record<string, string | undefined>` of
  the environment, read when the program starts), `process.argv`,
  `process.cwd()`, `process.exit(code)`, `process.exitCode`,
  `process.uptime()`, `platform`, `arch`, `pid`, and the listener budget
  packages set (`getMaxListeners`/`setMaxListeners`).
  `process.stdout.write(text)` and `process.stderr.write(text)` write the
  text as it is. `process.on`, `addListener`, `once`, `off`,
  `removeListener`, `removeAllListeners`, `listenerCount` and
  `emit(event, ...args)` keep and call listeners, in the order they were
  added; those of `SIGTERM`, `SIGINT`, `SIGHUP` and `SIGQUIT` are called
  (with the signal's name) when the process gets it, holding the module
  lock, and the process then does not end of it, as in Node: a job that
  stops cleanly on Cloud Run's `SIGTERM`. `NodeJS.Signals` is a string.
  Node's other events (`exit`, `uncaughtException`) are not emitted.
- A union of an object type and `Error`, as `PrismaClient | Error`:
  `x instanceof Error` (or `instanceof` its class) tells them apart, and
  the other branch reads what is left. `return reject(error)` of a
  `reject<T = never>(cause): Promise<T>`, in an async function, infers
  `T` from what the function returns.
- A union of a class and a Record, as `Headers | Record<string, string>`
  (the Web API's `HeadersInit`): `x instanceof Headers` tells them apart,
  and an object literal is the Record. `new Headers(request.headers)`,
  `new Response(body, { headers: upstream.headers })` and
  `headers: HeadersInit = {}` read so. A copy keeps each `Set-Cookie`
  apart, as `headers.getSetCookie()` gives them. `headers.entries()` and
  `values()` are arrays, by name, each once with its values joined (each
  `Set-Cookie` apart), and `Object.fromEntries(headers)`, as of any class
  with an `entries()`, reads them.
- A union of a primitive and a class, as `string | File` or
  `number | Money`: `x instanceof File` tells them apart (the other branch
  reads the rest, also when the union holds a base class of the one
  tested), `x === "driver"` compares the primitive and narrows to it,
  `x as string` reads the string a nullable one holds, and `String(x)`,
  `"a" + x` and `` `${x}` `` write the primitive or the object's
  `toString()`, as an `unknown` holding an object does too.
- A callback that returns nothing where a generic one is expected, as
  `db.run(async (tx) => { ... })` of `run<R>(fn: (tx) => Promise<R>)`,
  makes `R` `void`.
- `gode:sqlite`: `import { Database } from "gode:sqlite"`, then
  `new Database("app.db")` (or `":memory:"`), `db.exec(sql)`,
  `db.run(sql, ...params)` giving `{ changes, lastInsertRowid }`,
  `db.all<T>(sql, ...params)` and `db.get<T>(sql, ...params)` (undefined
  when there is no row). Rows are objects named by their columns, so a
  type for them names the columns; SQLite has no booleans, so a flag is a
  `number`. Its Go uses database/sql with modernc.org/sqlite (pure Go, no
  cgo), which godec lists in `gode_npm.json` for the build. SQL errors are
  thrown as `Error`s. A statement is prepared once and kept (up to 512 of
  them; a script of several statements runs as it is), and rows of an
  object type of numbers, strings, booleans, `unknown`, or one of them or
  `null`, are read straight from the columns into it, columns the type
  lacks left out; other row types, as `Record<string, unknown>`, read the
  rows as `JSON.parse` would, all their columns.
- A top-level call, such as `initDb()`, runs once: in a gopress app as the
  app is built, before it serves requests; elsewhere (a gonext app, a
  program) when the program starts, after the module variables are set, in
  source order. It cannot be an async call.
- A top-level guard, `if (manifest.isErr()) { throw manifest.error }`
  (an if of no else whose block only throws, its condition reading names,
  properties and `isErr()`/`isOk()`), narrows the variables after it:
  `export const zentraModule = manifest.value`. It throws where Node's
  does, as the first variable after it is set.
- Dates as a locale writes them: `d.toLocaleDateString(locales?, options?)`,
  `toLocaleTimeString`, `toLocaleString` and `new Intl.DateTimeFormat(...)`
  with `.format(d)` and `.formatToParts(d)` (`Intl.DateTimeFormatPart`s,
  `{ type, value }`). The options are an object literal of literal values:
  weekday, year, month (numeric, 2-digit, short, long), day, hour, minute,
  second, hour12, hourCycle (h11, h12, h23, h24; hour12 wins when both are
  given), dateStyle, timeStyle and timeZone (UTC or an IANA name;
  the local zone when left out). timeZone may be a string known as the
  program runs, `{ timeZone }` of a variable: a zone Go does not know is
  UTC there, where Node throws a RangeError. The formats of 66 locales come from
  Node's ICU (internal/datefmt, made by gen.mjs); a literal locale gode
  does not know is an error, and with no locales the default one is read
  from LC_ALL, LC_MESSAGES or LANG, as Node does.
- JSX in .tsx files, written as React's `renderToStaticMarkup` writes it:
  an element is HTML (type `React.ReactNode`, `JSX.Element`), built in a
  `strings.Builder` with its static parts joined at compile time. Strings
  and numbers are escaped as React escapes them; `className`, `htmlFor`,
  boolean and booleanish attributes, `style={{...}}` (or an object of
  strings and numbers, `style={styles.page}`, its `null` ones left out,
  or a React `CSSProperties`, held as an ordered record, as a function
  `toneStyle(status): CSSProperties` returns it),
  `dangerouslySetInnerHTML`, `<select value>`, `<textarea value>` and void
  elements follow React. `<div {...props}>` writes the properties of an
  object type of attributes (strings, numbers, booleans and a style), as
  the rest of props of React's `HTMLAttributes<HTMLDivElement>` that a
  component extends (`id`, `className`, `title`, `role`, `lang`, `dir`,
  `hidden`, `tabIndex`, `style` and the `aria-label`, `aria-labelledby`,
  `aria-describedby` and `aria-hidden` of it), those that are there, in
  the order the type declares them (React's is the order they were
  passed in); an attribute is either written or spread, not both.
  `ButtonHTMLAttributes<T>`, `AnchorHTMLAttributes<T>`,
  `TdHTMLAttributes<T>`, `SVGProps<T>` and React's other types of
  elements' attributes are those and `href`, `target`, `rel`, `download`,
  `type`, `name`, `value`, `placeholder`, `src`, `alt`, `htmlFor`,
  `form`, `disabled`, `colSpan` and `rowSpan`; `DetailedHTMLProps<A, E>`
  is `A`, `ComponentProps<"button">` those, `ComponentProps<typeof
  Card>` the props `Card` takes. `FC<P>` is a component of props `P`,
  `Key` a string or a number; `Ref<T>`, `ComponentClass` and
  `ForwardRefExoticComponent` are the browser's, of no type gode reads. A component is a function of its props, called
  where its element is (awaited when async); `c ? a : b`, `a && b`,
  `a || b`, `a ?? b` and arrays are children. Event handlers (`onClick`)
  run in the browser: in a gonext app they go in client components (see
  below); elsewhere they are not supported. `renderToStaticMarkup`
  of react-dom/server gives the HTML. Imports starting with `@/` are files
  of the program, as Next.js's alias.
- `import { Request, Response } from "gonext"` gives the types of gonext
  pages and API routes (gode-server's first file-routed framework on
  gopress, kept for its projects).
- `export default function Page` and `export default async function () {}`
  are the file's default export. `await r.json<T>()` reads as the await
  of the call. Qualified type names, as `React.ReactNode`, are allowed.
- A function returning `never`, as `notFound()`, ends the code after its
  call: `if (!task) notFound()` narrows `task` as a throw would.
- A function whose result type another file reads first may call a
  static method of a class declared after it, which may read a static
  field (`return Envelope.create(input)`, of `static create(...) { return
  Envelope.instance.create(input) }`): they are declared when read.
- A static method and an instance method can share a name
  (`Response.json()` and `response.json()`).
- Generic methods can be abstract and overridden (the visitor pattern's
  `accept<R>(v: Visitor<R>): R`): each instance of the base method makes
  the same instance of every override under it, with one Go name, so a
  call through the base dispatches. A type argument is also inferred from
  a class that `implements Visitor<number>`.
- An interface or object type may have a generic method, as a unit of
  work's `run<T>(input: { work: (tx: Tx) => ResultAsync<T, Error> }):
  ResultAsync<T, Error>` or a Prisma client's port's `$queryRaw<T>(query):
  Promise<T>` and `$transaction<T>(work: (tx: Tx) => Promise<T>):
  Promise<T>`: as TypeScript erases `T`, it is one Go function for every
  `T`, `T` an `any` in it. Each call infers `T`, also from the results
  of the arrows it is given, or takes it as written (`uow.run<string>(...)`),
  passes its arguments as the method's (an arrow giving a `number` made
  one giving the `any`) and reads what it gives as `T` (an array of rows
  `$queryRaw<Row[]>` gives, as `x as Row[]` reads it); an object literal
  implements it with a generic method (`run<T>(input) { ... }`), checked
  once with `T` unknown, and so does a class passed by its shape (below),
  its generic methods (`$transaction<R>`, and those of the classes of its
  properties, a client's delegates) called with their type parameters
  unknown, also when it is returned as the port, or inside a `Result`
  (`Result<PrismaClient>` as `Result<TransactionRunner<Tx>>`), and of
  optional parameters the port does not pass (`options?`, undefined); so
  does a class that `implements` the interface with a generic method of
  its own. An object of functions passes as another such port of
  some of its functions too (`OutboxTransaction` as the
  `DeadLetterTransaction` it extends at another type argument, whose
  `findUnique` gives a row of fewer properties): Go makes the port's value
  of its functions, each giving what it gives read as the port's. A
  callback that returns nothing given such a generic method
  (`$transaction(async (tx) => { ... })`) gives `undefined`. A property of a generic function type
  (`exec: <T>(fn: (ctx: Ctx) => Promise<T>) => Promise<T>`) is called as
  a generic function is, with `T` inferred from each call, and a generic
  alias of a function, an object or an intersection type
  (`ContextResolver<TCtx>`) infers its arguments from what is passed, as
  does an alias of another generic type (`type DeadLetterSqlDialect<TSql>
  = ZentraSqlDialect<TSql>`). A type parameter that is an object literal
  argument's type, `freeze({ ...base(id), type })` of `freeze<T extends
  DocEvent>(event: T): T` where an `ArchivedEvent` is returned, is the
  type expected of the call, which the literal is checked as, its literal
  types kept.
- `typeof o.v === "number"` narrows a property or a Record key of a union
  of primitives, and its negation narrows to the one other member, until
  the path is assigned. `typeof` of a value that may be missing is
  `"undefined"` then (`"object"` for `null`).
- `ConstructorParameters<typeof C>` of a class of the program is the tuple
  of its constructor's parameters, or of the class it extends, as
  `reason: ConstructorParameters<typeof ContractError>[0]`; as a rest
  parameter it is not supported.
- `Parameters<typeof f>` and `ReturnType<typeof f>` of a function of the
  program (not an async one), also of one declared further on or in
  another file whose result is inferred from its body (which may call
  methods of classes, as `url.searchParams.set`, read before the rest of
  the program), and `typeof f<T>`
  of a generic one, the type of that instance, and `Parameters<typeof f>`
  of a generic one, `f`'s parameters with each type parameter as its
  constraint; `[string, ...string[]]`, a
  nonempty array, is an array, and in a library's types `[File[],
  ...unknown[]]` is the elements before the rest.
- `...args: Parameters<typeof f>` of a function of the program, passed on
  as `f(...args)`, is `f`'s parameters, each of its type. A function or
  method that only returns a call of an async function, as `static
  render(...args: Parameters<typeof View>) { return View(...args) }`,
  returns its promise, so it is async: its callers await it. So does a
  method that only returns an async method's call of `this`, or of a
  property holding an instance of a class (`summary() { return
  this.rest.summary() }`, of `private readonly rest = new
  RestAdapter()` or a `rest: RestAdapter` parameter property).
- `Awaited<T>` is what `T` settles to: `Awaited<ReturnType<typeof f>>` of
  an async `f` is the type it resolves to, of a `ResultAsync<T, E>` the
  `Result<T, E>`. An async function or method may return
  `ReturnType<typeof f>` or `ReturnType<Limiter["consume"]>` of an async
  `f` or method, the `Promise` of what it resolves to (an `override async
  consume(...)` of the method it overrides). `PromiseLike<T>` is a `Promise<T>`, and `TypeError`,
  `RangeError` and `SyntaxError` are `Error` types. An async call passed
where a function takes a `Promise<T>` or `PromiseLike<T>` is awaited
first: the function gets what it resolves to.
- A `type` or `interface` declared in a function's body is the
  function's own (two functions may declare the same name). A generic function passed or stored as a value (`{ sortField }`)
  is its instance whose type parameters are their defaults or
  constraints.
- `Number(x)` of a value that may be missing is `NaN` where it is
  undefined (`const [, year] = match` of a group that did not take part)
  and `0` where it is null. `match[i]` read directly as a `string` is `""`
  for such a group, not `undefined`. `Number(x)` of an `unknown`
  (`Number(body.vehicleYear)` of a JSON body) converts what it holds as
  JavaScript does: a string's number, `0` of `null` and `""`, `1` of
  `true`, an array of one element that element's, `NaN` of `undefined`
  and of objects. `Number(x)` of an instance of a class with a
  `valueOf()`, as a Prisma `Decimal`, is the number of what `valueOf`
  gives. `Number.isFinite`, `Number.isInteger`, `Number.isSafeInteger`
  and `Number.isNaN` of an `unknown`, or of a number that may be
  missing, are `false` of what is not a number.
- A static field may read a module constant of a literal value
  (`static readonly message = MESSAGE`).
- Records spread into an object written without a type make a Record
  (`{ ...context, extra: 1 }`), and `cond ? { a: s } : record` is one.
  So does an `unknown` value, as `{ ...(args.where as object | undefined),
  tenantId }`: the properties it has when the program runs are copied, a
  Record's entries or an object's (an optional one when it is set), and
  nothing of `undefined` or `null`. The keys written after it are typed,
  the spread ones are `unknown`.
- `{ ...task, status }` written without a type keeps `task`'s type when
  it has every key; a key whose value is an object of other properties
  than that property's (`{ ...settings, qrImage: { ...settings.qrImage,
  url } }`) makes a new type, the property of the value's; the spread's
  property a later key replaces need not fit it. So does a value where
  the spread's property is `null` (`{ ...tab, content: message(label) }`
  of a tab whose `content` is `null`): the property is of its type.
- An object written without a type may spread a choice of two object
  literals (`{ id, ...(meta.source ? { source: meta.source } : {}) }`):
  the properties of a branch are optional, and set only when it is
  taken, also when it is the only spread and its condition narrows a
  value that may be `null` (`...(id ? { id } : {})`). `return []` beside `return [entry]`, and `cond ? [x] : []`, are
  arrays of the other's type.
- A plain object whose properties are all required and of type `T` can
  be passed or assigned where a `Record<string, T>` is expected. It is
  copied: changing the Record afterwards does not change the object.
- `xs.reduce(f)` without an initial value starts from the first element
  and throws a TypeError on an empty array.
- `console.log` evaluates all its arguments before it writes any, so an
  object a later argument changes is written as it is then.
- Type assertions: `x!` strips `null` and `undefined`; `x as never`
  where a type `x` passes as is taken, as a typed route is passed
  (`redirect(href as never)`), is `x`; `x as T` is a
  conversion when `x` is a `T` (`[] as string[]`, `JSON.parse(text) as
  Conf`, which decodes a `Conf`), drops `null` from a `T | null`, and
  reads an `unknown` as `T` (the value itself when it is one, else its
  JSON decoded as `T`; a function type, as `deps[0] as () => string`, the
  function itself, or `undefined` when it is not one; `null`, as a generic
  `T` bound to it reads). A `string` read as
  a union of string literals (`raw as Status`, `statuses.includes(raw as
  Status)`) is the string. `as const` and `satisfies T` check and keep the
  value's type, except that an array literal of elements of different
  types `as const` is a tuple (not one of object literals of data only, a
  catalog, which is an array of one type of them, as without `as const`, nor
  one of classes): `new Map(users.map((u) => [u.id, u] as
  const))`. One of rows, array literals of one length (`[["globex-cliente",
  a], ["acme-cliente", b]] as const`), is an array of tuples, each place
  of the type its elements share (the literals, when all are, as a
  `z.enum`'s members), which `for (const [id, tenant] of ...)` reads.
- An array literal of elements of different primitive types, or of
  `null` (`["Content-Type", auth ? "Authorization" : null]`, `[bucket,
  key, sizeBytes]`), is an array of their union, `(string | null)[]`,
  `(string | number)[]`; `join` writes `null` and `undefined` as `""`.
- An array literal of different classes of the program, as a module lists
  its handlers (`const driverApis = [AcceptApi, RejectApi] as const`), is
  an array of classes: spread where a class type is expected
  (`apis: [...driverApis, ...fleetApis]`), each is that class, and `.name`
  reads its name. Their statics are read on the class itself. The array,
  or its spread, passes where an array of a class type each of them
  passes as is expected (`readonly HandlerClass[]`, of `new () =>
  Handler`): `new H()` makes the class it holds.
- An array literal of objects of data (literals, names, and arrays and
  objects of them) whose properties differ, as a catalog's fields, is of
  one type of them all, as TypeScript reads it: each property of any of
  them, optional where one leaves it out, `T | null` where one is `null`
  and another a `T`, and `[]` of the other arrays' type. A property `null`
  in one and left out in another is not supported: gode holds one missing
  value of a property; where an `unknown` is expected (an array in a
  `Record<string, unknown>`, as `OR: [{ at: null }, { at: { lte: now } }]`),
  the array is of unknowns, each of its own type. The branches of `cond ? { at: null } : { at: "x" }` are
  of one such type too, and so are those of a chain, as `a ? {} : b ? {
  driverId } : { passengerId }`, whose properties are optional.
- An array literal of no type of other objects of different shapes, a
  module's providers (`{ provide, useClass: Clock }`, `{ provide,
  useFactory: (ids: unknown) => ... }`, `{ provide, useValue }`), and the
  spreads of such lists (`...(ok ? [{ ... }] : [])`, a function's that
  returns one), is of the union of their shapes, as TypeScript reads it:
  each literal widened (`"clock"` a `string`), an arrow of the types its
  parameters are written with, of an `unknown` result unless it is
  written, and shapes that differ only in a class (`useClass: Clock`,
  `useClass: Ids`) one of a class type of them. Such a list passes as an
  array of a union of no discriminant (a container's registrations, a
  class or `{ provide, useClass }` or `{ provide, useFactory }`): each
  object is copied as the first member it reads as.
- A property `null` of an object literal without a type, `const where = {
  tenantId, publishedAt: null }`, is of the type `null`, as TypeScript
  reads it: the object passes where a `{ publishedAt?: Date | null }` is
  read (a Prisma `where` or `data`), as does a `T` where a `T | null` is.
- Assignments are also values: `while ((m = re.exec(s)) !== null)`,
  `xs[i++]`, `a = b = 0`, `++x`, `x++` and `(total += x)`, in JavaScript's
  order of evaluation and only where `&&`, `||` and `?:` reach them. The
  target must be a name or a property or element of one.
- `x?.method()` calls the method when `x` is there and is `undefined`
  otherwise, and the rest of the chain is skipped with it, as in
  JavaScript: `p.tags?.filter(...).map(...).join(",")` and
  `a.tags?.slice(1).length`. `xs?.[0]` indexes the same way. A missing value prints as `undefined` when it
  comes from `T | undefined`, an optional field or parameter, `?.`, `find`
  or `pop`, and as `null` otherwise.
- `throw new Error(...)` and calls to functions that can throw become Go
  `error` results; `try`/`catch` catches them. The try block runs in a
  closure: `return`, `break` and `continue` inside it, through nested
  try blocks, leave it as JavaScript does. `finally` runs after the try
  (and catch) block however it ends, and the error, if any, goes on
  after it; a finally block cannot return, or break out of it.
- `async` functions take a `context.Context` and return an error. Awaits run
  in order; `const [a, b] = await Promise.all([f(), g()])` runs the calls in
  an `errgroup`, unless they touch module state. So do
  `await Promise.all(xs.map(async (x) => ...))` (or `xs.map(f)`, or
  `(x) => f(x)`) and `await Promise.all([f(a), f(b)])`, read as an array of
  results in order (a tuple when they are of different types, as
  `[rows, total]`): the first error ends the rest through the context.
  `ResultAsync.fromPromise(Promise.all([f(), g()]), toError)` runs them so
  too, its value the tuple of their results and its error the first one.
  A call that gives a `ResultAsync`, as `bus.execute<T>(...)`, is one of
  them too, read as `await` reads it, as its `Result`; such calls run one
  after another, as they hold their `Result` already. An element that is
  no call, a page's `params`, `searchParams ?? {}` or `canView ?
  load(id) : Promise.resolve(null)`, is what `await` makes of it, as
  `Promise.all` resolves it: those run in order, before or after the
  others as the array lists them. A function that returns the promise,
  `read(() => Promise.all([a(), b()]))` of `read<T>(work: () =>
  Promise<T>)`, is `async () => await Promise.all([a(), b()])`, as its
  caller awaits it. So is an arrow of no type expected whose body is an
  async call (`const read = (db: Tx) => db.row.findUnique(...)`), also in
  a function that is not async; where nothing says what it returns, `T` there is the
  tuple of the results also when they are of one type, as TypeScript
  reads it, so `.map(([grants, denied]) => ...)` takes each one.
  `await Promise.allSettled(xs.map(...))` and of `[f(a), f(b)]` of one
  type run the calls one after another, each giving its
  `{ status: "fulfilled", value }` or `{ status: "rejected", reason }`,
  `reason` an `Error`, narrowed by `status`. `new AggregateError(errors,
  message)` is an `Error` named `AggregateError`; its `errors` cannot be
  read back yet.
  A callback that changes what it does not declare (assigns it, pushes to
  it, calls a method or a function value) runs on one element after
  another instead, in order, where Node interleaves them at each await.
  `return f()` of an async `f` returns what it resolves to, and so does
  an arrow `(id) => this.render(id)` or `this.pages.render(id)` (an async
  method, or a property holding an async function, also through a
  Result's `value`, as `client.value.store.count()`) where a function
  returning a `Promise` is expected.
  `await new Promise((resolve) => setTimeout(resolve, ms))`, and a `sleep`
  helper written as a function or a top-level arrow returning it, waits as
  setTimeout, unless the context ends first. A helper returning
  `new Promise((resolve) => setTimeout(() => resolve(v), ms))`, as
  `delay<T>(ms, v: T): Promise<T>`, waits and then resolves to `v`, read
  when the timer fires.
  Any other `new Promise<T>((resolve, reject) => ...)` is a promise the
  program holds, as a value (`const timeout = new Promise<never>(...)`):
  the executor runs at once, and the promise settles once, when it or code
  it leaves behind (a timer's callback) calls `resolve(value)` or
  `reject(error)`; an error the executor throws rejects it. `await p`
  waits for it, letting go of the module lock, and gives the value or
  raises the error, as many times as it is awaited; `return new
  Promise(...)` of a function of `Promise<T>` returns what it resolves to.
  `const p = f()` of an async `f` that the block awaits later (`await p`,
  or `Promise.all([p, q])`), also `ok ? f() : Promise.resolve([])`, is
  such a promise: gode runs async code in order, so `f` runs there, to
  its end, and its result settles `p`; an error it raises is raised by
  `await p`, as JavaScript raises it. Code after `const p` that a
  JavaScript `f` would run while it waits runs after it here. A `const
  p = f()` that is never awaited stays an error: an `await` is missing.
  `await Promise.race([f(), p])`, of calls of async functions and of such
  promises, starts the calls as `void f()` does and gives what the first
  of them to settle gives (the first already settled, if one is): the
  others go on, and the program waits for them before it ends, as Node
  does. A promise of `never`, one that only rejects (a timeout), takes the
  type of the others; elements of different types are not supported, nor
  are `reject` of a value that is not an `Error`, an `async` executor, or
  a promise held in a variable or a field declared `Promise<T>` (that is
  the settled `T`). `() => f() ?? Promise.resolve()`, also of an optional
  `f?.(x)`, is the async arrow that awaits the call, or gives
  `Promise.resolve`'s value of no function. Arrows can be async anywhere a function value
  can be made, in functions that are not async too (`function logged(fn)
  { return async (n) => ... }`); they are called with `await`. A function
  type returning `Promise<T>`, as `(n: number) => Promise<number>`, is an
  async function: an async arrow or an async function passes as one.
  `() => Promise<void> | void`, as a publisher's `publish` that may or may
  not wait, takes an async function or one returning nothing, and is
  awaited (a method written so, `publish(e): Promise<void> | void { ... }`,
  is async, as one of `Promise<void>` is); so does `(ctx) => T | Promise<T>` of a type parameter `T` of a
  generic function, which takes one returning a `T` too (of another type,
  `R | Promise<R>` is `R`, which `instanceof Promise` tells apart). A
  parameter declared `Promise<T>` of a function the program only calls
  (`ignoreError(cache.find(key), null)`) is the promise it is: its
  argument runs where the call is made, as in JavaScript, and what it
  gave, its value or its error, is read where the function reads it, so a
  `try` around its `await` catches its error, and a promise awaited twice
  ran once. Elsewhere (a method, a function used as a value) a call of an
  async function passed, in an async function, to a
  parameter declared `Promise<T>` (`renderPage(loadContext(input),
  render)`) is awaited where it is made: the parameter is `T`, and its
  error is raised there. `undefined` is a value of `void`: the fallback of
  a `Promise<void>` (`ignoreError(cache.recordHit(id), undefined)`). A
  Go function value of it takes the `context.Context` of its caller
  first, so it runs in the context of the code that calls it (its locks
  of module state included), wherever it was made.
- A promise the program is handed is already settled: `Promise<T>`
  elsewhere than a result, as the `params: Promise<{ id: string }>` Next.js
  gives a page, is `T`; `await` of a value is the value, and
  `Promise.resolve(v)` is `v`.
- A promise is a value where it is consumed. gode runs async code in
  order, so a promise is what it resolves to, or the error it raises where
  it is made: `Promise.reject(e)` raises `e` (`Promise.reject(e) as never`
  passes as any value), `await (ok ? f() : Promise.resolve(null))` awaits
  the branch it takes, `p.then(f)` is `f` of `p`'s value (and of what `f`'s
  promise resolves to), `p.catch(f)` is `f` of `p`'s error, if any (a
  `Promise<void>`'s may give `undefined`: `audit().catch(() => undefined)`), and
  `p.finally(f)` runs `f` after `p`. A call of an async function needs no
  `await` where its promise is consumed so: `f().then(...)`,
  `Promise.resolve(f())`, `ResultAsync.fromPromise(f(), toError)` and
  `return f()`; elsewhere it must be awaited. A function that returns a
  `Promise` without being `async` is async (`function unwrap<T>(r):
  Promise<T> { return r.match(...) }`), and so is an arrow `() => f()` of an
  async `f` in an async function or where an async function is expected,
  also when it goes on with `then`, `catch` or `finally`
  (`({ skip, take }) => db.findMany({ skip, take }).then((rows) => ...)`).
  `then` and `catch` take one function, which may be async in an async
  function and in the promise `ResultAsync.fromPromise(p, f)` reads of a
  function returning a `ResultAsync` (`create(...).then(toRecord).catch(
  async (cause) => { const existing = await findUnique(...); ... })`).
- Static methods can be generic: `static json<T>(data: T): Response`.
- Tuples (`[number, number]`, `[string, T][]`, `[string, number?]`, up to 8
  elements) are Go structs with a field per element, written and read as
  JSON arrays. They are indexed by number literals (`r[0]`), destructured
  (`const [lo, , hi] = t`, `for (const [k, v] of pairs)`) and shared by
  reference like arrays; a trailing optional element left out is not in
  their `length` or JSON. An array is destructured too
  (`const [cmd, arg] = line.split(" ")`): each name is `T | undefined`,
  undefined past the end, as in JavaScript.
- Object destructuring, `const { id, name: who, addr: { city }, zip = "-",
  ...rest } = user`, is the property reads it stands for (`...rest` is a
  copy of the other properties), in declarations, parameters
  (`function f({ lines }: Order)`, `({ qty, price }) => ...`), and
  `for (const { id } of users)`; array patterns may hold object patterns,
  defaults (`const [k = "", v = ""] = part.split("=")`) and a rest
  (`const [first, ...others] = xs`, a new array). `const { tenant, user }
  = ctx.value` reads `ctx.value.tenant`, so a check before it
  (`if (!ctx.value.tenant) return`) leaves `tenant` not null.
  `let a = 1, b = 2` declares both. `a ||= b`, `a &&= b` and `a ??= b` are
  `a = a || b` and so on, `a` being read again. `Object.keys(obj)` lists
  an object's properties, optional ones when set.
- Spread: `[...xs, y, ..."text"]` builds a new array from the elements of
  arrays (copied) and the characters of strings, and `xs.push(...ys)`,
  `Math.max(...xs)`, `Math.min(...xs)` and `Math.hypot(...xs)` take them as
  arguments. Spreading into other calls or into a tuple is not supported.
- Arrays are Go slices: elements written through one name are seen
  through the others, but `push`, `pop`, `shift`, `unshift` and `splice`
  change the length only where they run. So they run where the array is
  kept: a variable, a property,
  an element, or a Map entry (`m.get(k)!.push(x)` writes the entry back,
  and so does `const list = m.get(k); if (list) list.push(x)` when the
  Map and the key are consts, literals or their properties and each
  change is a statement of its own).
  Any of them on a parameter, or on a local that holds an array kept
  elsewhere too (read from a property, element, Map entry or other
  variable, or stored or passed to a function before the call), is
  reported, since the other names would not see it; `const list =
  m.get(k) ?? []; list.push(x); m.set(k, list)` stores it back and is
  accepted.
- `switch` compares each case with `===` in order, runs `default` when none
  matches (wherever it is written) and falls through a case that does not
  end in `break`, `return`, `throw` or `continue`; `switch (true)` with
  conditions as cases works too. `do { ... } while (cond)` runs the body
  first, and `continue` in it goes on to the condition. `for (const k in
  record)` visits a `Record<string, T>`'s keys in their order; over other
  values use `for...of`.
- Using a `const` or `let` before its declaration in the same function
  (`const n = words.length; const words = 3`, `const x = x + 1`, or from an
  inner block) is an error (`GODE_BIND_005`), since JavaScript throws there
  (the temporal dead zone). A loop variable or an inner block's variable
  that reuses a name declared later is fine. An arrow that uses a local
  declared after it is not supported yet, although JavaScript allows it
  when the arrow runs later: declare the variable first.
- The callbacks of built-in methods (`xs.map(...)`, `filter`, `reduce`,
  ...) run within the call, so a call in them that can throw, as any npm
  function can, throws out of the method's call: `xs.map((s) => parse(s))`
  stops at the first error, which `try`/`catch` around it catches. Go
  carries the error out of the callback as a panic the call recovers.
- `Date` is a `*godeDate`, milliseconds since the epoch (`NaN` for an
  invalid date), shared by reference. `new Date()`, `new Date(ms)`,
  `new Date(text)`, `new Date(date)` and `new Date(y, m, d, h, min, s, ms)`,
  `Date.parse` and `Date.UTC`, `Date.now()` and `Date.now` as a value (a
  clock, `now: () => number = Date.now`), the `get`/`set` methods in local time and
  UTC (setters overflow into the next field as in JavaScript), `getTime`,
  `getTimezoneOffset`, `toISOString` (which throws on an invalid date),
  `toUTCString` and `toDateString` work, and `<`, `>`, `+d` compare and read
  the time. Local time follows the process's `TZ`, as in Node, including
  daylight saving changes (a skipped time moves on, a repeated one is the
  first). `console.log(d)` prints the ISO text and `JSON.stringify` writes
  it. `Date.parse`
  reads the ISO format and the common forms besides (`2024/03/10 8:05`,
  `Mar 10 2024`, `Sun, 10 Mar 2024 12:00:00 GMT`). `toString`,
  `toTimeString` and the `toLocale` methods are not supported: their text
  depends on the time zone's name and the locale.
- Functions that read or write mutable module variables run under one lock,
  because requests run concurrently in Go but never in JavaScript: a
  synchronous function runs whole, as in Node. Module values that never
  change after they are made take no lock: a `const` instance of a class
  whose fields are strings, numbers or booleans only its constructor
  assigns (`const db = new Database(path)`), or instances of such classes,
  or an interface of methods only such classes implement (a service
  holding its repository as a port), a `const` array or `Record` of
  primitives that is only read (`includes`, `map`, `length`, `xs[i]`,
  `LABELS[k] ?? k`, `for...of`, spreads; `r[k] = v` and `delete r[k]`
  write it), a `const` array of objects of them, and a `const` object only
  passed to `JSON.stringify` (Next's `metadata`, nested objects and
  `title: string | { template, default }` too), when no object's field
  of theirs is assigned, nor an array of theirs changed (`push`, `sort`...),
  anywhere in the program. Functions that only query a `gode:sqlite` database share the
  lock with each other (a read lock), and those that write take it alone,
  route handlers too; a call through an interface does what the classes
  implementing it do (`this.tasks.list()` reads, `this.tasks.insert(t)`
  writes). A callback reads and writes for whoever runs it: an inline
  one (`xs.forEach(...)`, `xs.map(...)`) and one a package calls, for the
  function passing it; one kept as a value (an arrow, a function passed by
  name, `repo.list` taken off an interface), for every call of a function
  value, which holds the lock while it runs; a module value holding a
  function holds its body, so calling it there takes no lock twice;
  a file database has one writing connection and as many reading ones as
  CPUs (queries inside `BEGIN ... COMMIT` use the writing one).
  An async function lets go of the lock while it awaits a timer
  (`await new Promise((r) => setTimeout(r, ms))`) or the branches of a
  `Promise.all`, and takes it again before going on: as in Node, other
  requests run meanwhile and see what it changed before the await. Branches
  of a `Promise.all` that run in parallel count together: the lock is let go
  once all of them wait. So does a query of a Prisma client (`findMany`,
  `$queryRaw`, a transaction's start and end) while it waits on the
  database (each client opens, as Prisma does, up to the URL's
  `connection_limit` connections, twice the physical CPUs and one without
  it), a `fetch` while it waits on the server, and a Pub/Sub
  `publishMessage` while it waits on Pub/Sub: requests at once
  of a handler that writes module state run their queries in parallel, as
  Node runs other code at their awaits. An async call that a synchronous
  function makes (a handler that gives a `ResultAsync`, a function value
  called with no context) lets go of the lock its goroutine holds for
  writing, too: the program knows the running goroutine from
  `gode_goroutine.go` and its assembly (amd64, arm64), which `godec`
  writes next to `gode_gen.go`. Built without them, or on another
  architecture, such a call keeps the lock while it waits.

Supported library surface: `String`, `Number`, `Boolean`, `parseInt`,
`parseFloat`, `isNaN`, `isFinite`, `NaN`, `Infinity`, `Number.isInteger`,
`isNaN`, `isFinite`, `isSafeInteger`, `parseFloat`, `parseInt` and its
constants (`MAX_SAFE_INTEGER`, `EPSILON`, ...), `Math.*` (with `hypot`,
`atan2`, `cbrt`, `log2`, `log10`, the trigonometric and hyperbolic
functions and the constants), `toFixed`, `toPrecision`, `toExponential` and
`toString(radix)` on numbers, written digit for digit as V8 writes them,
`at` on strings and arrays, `entries()`, `keys()` and `values()` on arrays
(iterators, as for Maps), `Array.isArray`, `Array.from` (of an array, a
string, a Set, a Map or an iterator, maybe with a function, or of
`{ length: n }` with a function), `Object.entries` and
`Object.values` on `Record<string, T>` and on objects whose properties
have one type (those set, in order), and with `Object.keys` on an
`unknown` that `typeof value === "object"` told is an object (its
properties, of unknown values, as `{ ...value }` reads them), `JSON.stringify` (also `JSON.stringify(v, null,
space)`, indented as JavaScript does; replacers are not supported),
`JSON.parse` (below), `split(sep, limit)`, `normalize()` (`"NFC"`,
`"NFD"`, `"NFKC"` and `"NFKD"`, as Node's ICU, from tables built into the
program), `toUpperCase`/`toLowerCase` as JavaScript maps case (`ß` is
`SS`, `Σ` ending a word is `ς`), and `toLocaleUpperCase`/`toLocaleLowerCase`
with a written locale other than tr, az and lt, whose rules differ (zod's
`.toLowerCase()` and `.toUpperCase()` still map one character to one), `console.*`,
`Date` (above), `Object.keys`/`values` on `Record<string, T>`, the common string
methods, and the common array methods (`map`, `filter`, `find`, `reduce`, ...)
with inline arrow callbacks or functions passed by name (`xs.map(double)`,
called with the arguments they take; `xs.filter(Boolean)`, `xs.map(Number)` and
`xs.map(String)` convert each element; a callback of `map`, `filter`,
`find`, `findIndex`, `some`, `every` or `forEach` may take the array as a
third parameter, as `values.filter((v, i, all) => all.indexOf(v) === i)`).
Where an array of an object type is
expected (a return type, an annotation, a parameter), the objects a `map`
callback returns are of that type. `reduce<T>(f, init)` takes `T` as
the accumulator's type, as does `reduce` where a `T` is expected of it
(`const s: Stats = xs.reduce(..., { ... })`). `filter` and `find` with a type
guard narrow their elements as TypeScript does: `raw.filter(isText)` on an
`unknown[]` is `string[]` (to a primitive), and
`pets.filter((p): p is Pet => p !== null)` drops the `null`.

`JSON.parse(text)` gives the type expected of it (`const conf: Conf =
JSON.parse(text)`, a parameter, a return value), decoded from the JSON, or
`unknown` with objects in key order. Text that is not JSON throws V8's
SyntaxError message, with the same position, line, column and quoted
context (`Unexpected token '}', "{"a":}" is not valid JSON`); a reviver is
not supported. `JSON.stringify` of `unknown` values writes `NaN` and
`Infinity` as `null` and `-0` as `0`, as JavaScript does.

Regular expressions run on Go's `regexp` with JavaScript's semantics:
literals and `new RegExp(pattern, flags)` (an invalid pattern throws its
SyntaxError), `test` and `exec` with `lastIndex`, `match`, `matchAll`,
`replace` and `replaceAll` (with `$&`, `$1`, `$<name>`, `` $` ``, `$'`, or
a function), `split` and `search`. Match arrays carry `index`, `input` and
`groups`; indices count UTF-16 code units, global loops step past empty
matches as JavaScript does, `\s` and `.` follow JavaScript's line
terminators and whitespace, and `console.log`/`JSON.stringify` write
matches as Node does, groups that did not take part as `undefined`.
Patterns with lookahead or lookbehind (`(?=`, `(?!`, `(?<=`, `(?<!`) or
backreferences (`\1`, `\k<name>`), which RE2 cannot run, run on a
backtracking matcher built into the program (internal/jsregex), with
JavaScript's semantics: thousands separators with
`/\B(?=(\d{3})+(?!\d))/g`, password rules, `split(/(?=[A-Z])/)`. Each
character test there is still the RE2 translation of its atom. The
compiler rejects the `y` and `v` flags. Two differences remain: in a
repeated group of a pattern RE2 runs, Go keeps the captures of earlier
iterations and accepts an iteration that matches nothing, where JavaScript
resets the captures and rejects the empty iteration (`/(?:(a)|b)+/` on
`"ab"`; the backtracking matcher does as JavaScript); and without the
`u` flag JavaScript matches UTF-16 code units, so `.` takes half of an
emoji where Go takes all of it. A `string.replace(text, ...)` with a
string pattern now also expands the `$` patterns.

`console.log` writes values as Node's `util.inspect` does:
`{ name: 'a', tags: [ 'x', 'y' ], parent: null }`, strings quoted inside
values, objects nested past depth 2 as `[Object]`, one entry a line past 80
columns, long arrays of short entries in columns (numbers aligned right),
more than 100 elements as `... n more items`, and an optional property
that is not there left out. Its rules are ported from Node's
`lib/internal/util/inspect.js` and applied to program objects, arrays,
tuples, `Record`s, `Map`s, `Set`s, `Date`s and `unknown` values from
packages; an Error prints its message, not a stack.

The Math functions and `**` compute what Node computes, bit for bit: Go's
`math` package rounds the last digit differently for hundreds of inputs out
of thousands. `internal/v8math` is a port of V8's fdlibm code
(`src/base/ieee754.cc`) for the transcendental functions and of the pow of
Arm's optimized-routines, which V8 gets from glibc, with the fused
multiply-adds glibc uses on x86-64 CPUs with FMA (most current ones). A
program carries only the functions it calls.

`sort` and `reverse` change the array in place and return it, and
`toSorted` and `toReversed` return a copy. Sorting is stable, as in V8;
with a compare function (`(a, b) => a.age - b.age`, a function by name or
an npm function such as date-fns's `compareAsc`) a negative result puts
`a` first, and without one strings, numbers and booleans are ordered by
their text in UTF-16 code units, as JavaScript does (`[10, 9, 1].sort()`
is `[1, 10, 9]`).

A value of type `unknown` can be compared with a string, number or boolean
(`v === "ada"`), and `typeof v === "string"` (or `"number"`, `"boolean"`)
makes it that type where the test holds:

```ts
function describe(v: unknown): string {
  if (typeof v === "string") {
    return v.toUpperCase()
  }
  return typeof v === "number" ? "n" + v * 2 : "other"
}
```

`Map<K, V>` and `Set<T>` keep insertion order and compare keys as
JavaScript does: strings, numbers and booleans by value (`NaN` is one key,
`-0` is `0`) and objects and Dates by identity; other key types (arrays)
are reported. `new Map(entries)`, `new Set(values)`, `get` (`undefined`
when missing), `set`/`add` (chainable), `has`, `delete`, `clear`, `size`
and `forEach` are supported, and `for...of`, spread and `Array.from` read
them and their `keys()`, `values()` and `entries()` iterators live: an
entry added during the loop is visited, one deleted is not, as in V8.
`console.log` writes them as Node does (`Map(2) { 'a' => 1, 'b' => 2 }`,
one entry a line when long); `JSON.stringify` gives `{}`.
`WeakSet<T>` of objects (`new WeakSet<object>()`, also as a parameter's
default) has `add`, `has` and `delete`, by identity, arrays among them;
Go holds what it has until it is deleted.

A `Record<string, T>` keeps JavaScript's key order: `Object.keys`,
`Object.values` and JSON list array indexes (`"2"`, `"10"`) ascending and
then the other keys as they were added; assigning an existing key keeps
its place. In Go it is a `*godeRecord[T]`, a map with its keys in order.
`params?.driverId` and `params?.[key]` of a Record that may be undefined
are `undefined` when it is, or has not the key, with `??` too.

An `unknown` (Go's `any`) holds `null` and `undefined` apart, as
JavaScript does: `undefined` is `nil`, as a property that is not set or a
key that is not there, and `null` is `godeNull`, as `JSON.parse` and a
SQLite `NULL` give it. `typeof`, `=== null`, `=== undefined`, `String`,
`console.log`, `JSON.stringify` (which leaves out a property that is
undefined) and zod tell them apart; `== null`, `??` and truthiness take
both. A value that may be missing becomes an unknown as what it is when
missing: `null` for `T | null`, `undefined` for `x?: T`.

Type guards narrow where they return true: `function isText(v: unknown):
v is string` makes `v` a string inside `if (isText(v))`, and a guard of a
`T | null` makes it a `T` (`if (!isItem(x)) return` too). An `unknown` is
narrowed to `string`, `number` or `boolean`, which Go asserts, and to a
`Record`, an array or a plain object type, as a contracts package checks
data it receives:

```ts
function isRecord(v: unknown): v is Record<string, unknown> {
  return v !== null && typeof v === "object" && !Array.isArray(v)
}
function parse(v: unknown): Item[] {
  if (!isRecord(v) || !Array.isArray(v.items)) throw new Error("no items")
  return v.items.filter(isItem)
}
```

The guard's argument may be a property (`isRecord(value.data)`), as may
`typeof value.id === "string"` and `Array.isArray(value.items)`, and
`xs.filter((x) => typeof x === "string")` of an `unknown[]` is a
`string[]`. Go reads the value as the type the check found: itself when
it already is one, a copy through JSON otherwise (a program's object passed
as `unknown` and read as a `Record`).

Discriminated unions of object types work as in TypeScript:

```ts
type Shape = { kind: "circle"; r: number } | { kind: "rect"; w: number; h: number }
function area(s: Shape): number {
  switch (s.kind) {
    case "circle": return Math.PI * s.r * s.r
    case "rect": return s.w * s.h
  }
}
```

One property has a different string literal type in each member, or
`true` and `false` (`ok: true` / `ok: false`). Comparing it (`===`, `!==`,
`switch`, with `&&`, `||`, early returns, `continue`) narrows the variable
to the members it allows, and a `switch` with a case for every member
counts as returning. Locals, parameters and consts are narrowed, the
module's own and those it imports, a package's included (`if
(emptyResult.ok)`); a `let` of the module is not, as another function may
set it in between. Properties every member has can be
read without narrowing (one optional in some members, `undefined` where
it is missing), and one of different primitive types in them
(`name: string` and `name: number`) as their union. Go holds the union as
an `any` with a pointer to the member's struct (anonymous members are
named after the union, as `ShapeCircle`), so values keep reference
semantics; unions may be recursive, and console.log and JSON show them as
Node does.

A union need not have such a property, as TypeScript's need not: a
literal property may be the same in several members (`mode: "exact"` of
`{ mode: "exact"; url } | { mode: "exact"; url; tenantId } | { mode:
"local"; tenantKey; url }`), and comparing it narrows to all of those;
`"tenantId" in api` then narrows by the property, as of any union. A
property path is narrowed too (`profile.api.mode === "exact" &&
"tenantId" in profile.api && profile.api.tenantId`, in an arrow given to
`some` or `find` as well), also through an optional chain where it holds
(`if (local?.api.mode !== "local") return` leaves `local` there and
`local.api` the local members), until the path is assigned; a const
destructured from it narrows it too, as TypeScript's do (`const { kind }
= props; kind === "passenger" ? props.profile : null`), and a const of
a condition does where it is tested, as TypeScript's aliased conditions
(`const isPassenger = passenger !== null; isPassenger ? passenger.status
: ...`, of consts). A property of a type in one member that extends its
type in another (`stats: Stats` and `stats: DriverStats`) reads as the
base. `a ?? b` of two
object types, or unions of them, is either (`passengerProfile ??
driverProfile`, a `Passenger | Driver | null`). An object
literal is of the first member that has its properties and whose types
take the literals it is written with (`{ name: 1 }` of `{ name: string }
| { name: number }`). A value read from `unknown` (`JSON.parse(text) as
Api`, a zod schema's output) is the member its discriminant names, or else
the first that fits it, trying those of more required properties first: of
its required properties, with their literals, and none other first. A
`z.union` of object schemas and of unions of them is one union of their
members. Not supported: setting a property on the un-narrowed union.

A string compared with a literal is that literal where it holds, and not
`null`: `if (tab === "viajes" || tab === "valoraciones") return tab`, of
a `string | undefined`, returns a `"viajes" | "valoraciones"`. A number
or boolean that may be `null` compared with a literal is not `null`.

Unions of `string`, `number` and `boolean` (maybe `| null`), as
`type Cell = string | number`, hold any of their members, as an `any` in
Go. `typeof c === "number"` narrows `c` to a number where it holds and
to the other members where it does not (`typeof c === "number" ?
c.toFixed(2) : c.toUpperCase()`). Without narrowing they print in
templates, `+` with a string and `String(c)` as JavaScript writes them,
compare with `===` to literals, and log and serialize as Node does. A
value is assignable to the union when its type is a member, or a union
of members. `typeof` narrows a primitive that may be missing too: `typeof
v === "number"` of a `number | undefined`, and `typeof c.iat ===
"number"` of an `iat?: number` or a `number | null` property, are the
number where they hold.

Primitives and object types mix, as `type Tree = number | string |
Leaf | Pair`, `string | { formula: string } | null` (several object
types need a discriminant), `string | Record<string, unknown>` (the
Record alone) or `string | Date` (the Date alone). Go holds the union as
an `any`; `typeof t === "number"` narrows to the primitives and `typeof t
=== "object"` (or the narrowing away of every primitive) to the objects,
which `t.kind` then tells apart as in any discriminated union. `value
instanceof Date` narrows to the Date where it holds and to the rest where
it does not, and tells a Date apart in an `unknown` too.

The members may also be a symbol, a class type, a function and an array,
each one of its kind, as a DI container's `type Token = string | symbol |
(abstract new (...args: any[]) => unknown) | TypedToken`, `type Inject =
readonly Token[] | Record<string, Token>`, `type Registration =
ProviderClass | ClassProvider | FactoryProvider | ValueProvider`, `((id:
string) => string) | Record<string, string>` and `Result<T[], Error> |
T[]`. `typeof x === "symbol"` and `=== "function"`, `Array.isArray(x)`,
`"key" in x` and a type guard (`isTypedToken(token)`, of an `unknown`
parameter: the members it takes, or the others) narrow a name or a
property path; such a union is a Map key, and `String(x)` writes it as
JavaScript does. `"key" in value` of an `unknown` tells whether it is an
object with the property.

An `unknown` read as an object type with methods (`dependency as
RepositoryPort`) is the object, an instance of a class that implements
it, or another object, of the members the type names; `Reflect.construct
(Repo, deps)` of a class makes an instance of the `unknown` arguments,
each read as the constructor's parameter. An object type of no name
(`input as { toPrimitives?: () => unknown }`) reads the same, its
functions the object's methods. `X | unknown` is `unknown`.
`"isErr" in value` also narrows a union of object types and arrays (an
object type that declares the property, or the others), and an optional
property of such a union takes `options?.inject` (the union or
`undefined`); `Array.isArray` of one tells its arrays. An async function
may return a `ResultAsync` where its other returns give a `Result`
(`return err(e)` and `return okAsync(v)`): it is awaited, as is a
`ResultAsync` returned by an async function declared to return a
`Promise<Result<T, E>>` (`return repo.find(id).map(toView)`).
`"execute" in value` of an `unknown` makes `value.execute` an `unknown`:
an object's property, its method bound to it, a class's static method,
a Record's entry, or `undefined`. `Reflect.apply(fn, undefined, [a, b])`
calls a function held as `unknown` with arguments read as its
parameters' types (an object for an object type sets its properties,
functions and class instances as they are, as `{ ...context, zentra }`
to an API handler; one that does not fit is read through JSON), what it
gives an `unknown`; `await` of a call that gives an `unknown` is what it
gives. `x instanceof C` also takes a value of an interface a class
implements (the instance it was made of) and a generic class
(`handler instanceof ZentraCommandHandlerBase`: an instance of any of
its instances, or of a class under one).
`symbol.toString()` is `Symbol(description)`.
A function declared in a function's body (`function set(key: string,
value: string | null) { ... }`) is a const of an arrow, where it is
written: it reads and writes the variables declared before it. A
parameter of `T | null | undefined` checked with `value === null ||
value === undefined` takes the second check too.

Not supported yet: generic or generator functions declared in a
function's body, generic arrows, `any`, unions of other
types besides `T | null`, primitive unions, literal unions,
discriminated unions and their mixes with primitives, and
async callbacks of built-in methods other than in `Promise.all(xs.map(...))`.

## Next.js apps (gonext)

A program with a Next.js App Router `app/` folder (under the source
folder, or its `src/`) compiles to a Next.js app served by
github.com/Gode-Ts/gonext, a Go runtime. The files are written as in
Next.js. As Next.js builds, gode compiles the files the app serves: those
under `app/`, the `middleware` (or `proxy`) and `instrumentation` files,
and the files they import (relative or `@/`), not the others beside them,
as a script that starts the server under tsx.

- `page.tsx`, `layout.tsx` (nested), `not-found.tsx` and `route.ts`, in
  folders that make the routes: `[id]`, `[...slug]`, `[[...slug]]`,
  route groups `(name)`; `_private` folders are not routes. A folder's
  `loading.tsx` streams its page (see Streaming). `error`, `template` and
  `default` files are left out.
- A page or layout is its default export. Its props are read from the
  request: `params` and `searchParams`, typed as Next.js types them
  (`params: Promise<{ id: string }>`, which `await` reads), and a
  layout's `children`.
- `export const metadata: Metadata = { title, description, keywords,
  robots, icons }` or `export async function generateMetadata(props)`; a
  page's values override its layouts'. `icons` is a URL or `{ icon,
  shortcut, apple }`, written as Next.js does: the shortcut icons, the
  icons, the apple touch icons, then its `<meta name="«nxt-icon»"/>`. A layout's `title: { template: "%s ·
  Tareas", default: "Tareas" }` applies to the titles below it;
  `{ absolute }` skips the templates.
- `middleware.ts` (or `proxy.ts`, as Next.js 16 names it) next to `app/`
  runs before the requests its `config.matcher` takes (`"/admin/:path*"`,
  `"/((?!api|_next).*)"`, a string or an array of them): its
  `NextResponse` answers instead of the route, `NextResponse.next()` goes
  on with the headers it set, `NextResponse.next({ request: { headers }
  })` goes on with the request's headers replaced by those (as Next.js, a
  nonce or a client IP for the route), `NextResponse.rewrite(url)` serves
  another path, `NextResponse.redirect(new URL("/login", request.url))`
  redirects. `request.nextUrl.clone()` gives a URL to change:
  its `pathname`, `search`, `hash` and `searchParams` set, `href` follows.
  A server action meets the middleware of the page it was posted from (its
  Referer), as in Next.js, where actions post to the page's URL; as Next.js
  advises, check the session inside the action too.
- `route.ts` exports `GET`, `POST`, `PUT`, `PATCH`, `DELETE`, `HEAD` and
  `OPTIONS`, of `(request: Request | NextRequest, { params })`, returning
  a `Response` or `NextResponse` (`NextResponse.json(data, { status })`,
  `new Response(body, init)`, `Response.redirect`). `request.json<T>()`
  (or `request.json()` typed by what reads it: `(await request.json()) as
  Body`, `const body: Body = await request.json()`, `(await
  request.json().catch(() => ({}))) as Body`), `request.clone()`,
  `response.body` (a stream, see below; `null` of a response with none),
  `response.clone()`,
  `new URLSearchParams({ tab })` and its `set`, `append` and `delete`
  (written as the browser writes them, a space as `+`), a URL's
  `username` and `password`, and `new URL(text)` of what is not a URL,
  which throws a `TypeError` ("Invalid URL") the program may catch,
  `fetch(url, { method, headers, body, signal: AbortSignal.timeout(ms) })`
  (Go's net/http, waiting without the lock; it rejects with a TypeError,
  "fetch failed", or a TimeoutError, as Node's; the body a string, or a
  `Blob` or `File` sent with its type), `text()`, `formData()` (of a
  multipart form too: `form.get("photo")` is a `File`, with its `name`,
  `size`, `type` and `text()`, which `instanceof File` tells from a
  field's string; a `FormDataEntryValue` is `string | File`;
  `entries()` and `values()` list the fields in the order the form sent
  them),
  `headers.get()`, `nextUrl.searchParams`,
  `cookies`. The methods may be consts too: `export const GET = async
  (request: Request) => ...`, an auth library's handlers, `export const
  { GET, POST } = handlers`, or what a function makes, `export const GET =
  ownerApi("drivers.list")`: called as Next.js calls them, with the request
  and `{ params }` (a handler that takes fewer leaves the rest), and
  awaited whether they return a `Response` or a `Promise` of one. `next/server.js`,
  `next/navigation.js` and the other `.js` names are the same modules.
- The Web API is not only for apps: a program, or a package it imports,
  that uses `Response`, `Request`, `Headers`, `URL`, `URLSearchParams`,
  `FormData`, `Blob`, `File`, `AbortController`, `AbortSignal`,
  `DOMException`, `TextEncoder`, `TextDecoder`, `Uint8Array`,
  `Uint32Array`, `ArrayBuffer`, `ReadableStream`, `TransformStream`,
  `btoa`, `atob`, `crypto.getRandomValues` or `crypto.subtle` (also as
  `globalThis.crypto`) gets the same classes, as Go of
  the program (no gonext). It
  makes and reads responses (`new Response(JSON.stringify(e), { status:
  404, headers })`, `Response.json`, `Response.redirect`,
  `await response.text()`), requests and URLs; a program that declares or
  imports one of these names keeps its own.
- `new AbortController()`, its `signal` and `abort(reason)`;
  `AbortSignal.abort(reason)`, and a signal's `aborted`, `reason` (a
  `DOMException` AbortError when no reason is given), `onabort`,
  `addEventListener("abort", f, { once })`, `removeEventListener` and
  `throwIfAborted()` (which throws an `Error` of its reason's text when the
  reason is not an `Error`, as gode throws Errors only). A listener takes
  no event. `new DOMException(message, name)` is an `Error` of that name.
  `new Request(request, { signal })` copies a request, init's over it;
  `request.signal` is the one its init gives. The signal of a request
  gonext serves never aborts yet: the client going away does not reach it;
  it cancels the response's stream instead (below).
- Bytes and streams: `new TextEncoder().encode(text)` is a `Uint8Array` of
  its UTF-8, `new TextDecoder().decode(bytes, { stream: true })` reads it
  back (invalid bytes as U+FFFD, a character cut at the end kept for the
  next call); a `Uint8Array` (`new Uint8Array([104, 105])`, or of a
  length) has `length`, `byteLength`, `subarray` and `slice`, and
  `bytes[i]` reads a byte, `undefined` past the end (a file signature's
  `b[0] === 0x89 && b[1] === 0x50`), `for (const byte of bytes)` reads
  them all and `join` writes them; a byte is not written by index yet.
  `new Uint8Array(buffer)` reads an `ArrayBuffer`, and `bytes.buffer` is
  one. A `Uint32Array` (of a length, or of numbers, each modulo 2^32) has
  `length`, `byteLength`, `xs[i]`, `join` and `for...of`.
- Web Crypto and base64: `crypto.getRandomValues(bytes)` fills a
  `Uint8Array` or a `Uint32Array` of at most 65,536 bytes with random
  ones and gives it back (a `QuotaExceededError` past that),
  `crypto.randomUUID()` is a UUID v4, and `await
  crypto.subtle.digest("SHA-256", data)` the digest of a `Uint8Array` or
  an `ArrayBuffer`, an `ArrayBuffer`, of `SHA-1`, `SHA-256`, `SHA-384` and
  `SHA-512` (by any case; a `NotSupportedError` of another).
  `globalThis.crypto`, `globalThis.btoa`, `globalThis.atob` and
  `globalThis.fetch` are those names. `btoa(text)` is the base64 of
  characters of U+0000 to U+00FF, and `atob(base64)` reads it back as
  Node does (whitespace and missing padding allowed); either throws an
  `InvalidCharacterError` `DOMException` with Node's message where the
  text is not of that kind.
  `new ReadableStream<Uint8Array>({ async start(controller)
  { ... }, cancel() { ... } })` is chunks its source enqueues
  (`controller.enqueue`, `close`, `error`); `stream.pipeThrough(new
  TransformStream({ start, transform(chunk, controller), flush }))` gives
  what the transformer makes of them, synchronous functions in gode, and
  `stream.cancel(reason)` calls the source's `cancel`, also of the stream
  piped in. `new Response(stream, init)` has it as its body: `await
  response.text()` waits for its end, and a route handler's is sent by
  gonext as its chunks come, server-sent events among them, and canceled
  when the client goes away. `response.body` is a `ReadableStream` (or
  `null`), one of text giving it whole: `new Response(upstream.body)` has
  its text. A chunk is handed on as it is enqueued, not on a later turn
  as Node does, and there is no backpressure; `getReader()` and
  `pipeTo` are not supported yet.
- Server actions: the async functions a `"use server"` file exports, or
  whose body starts with `"use server"`, and the consts it exports, as a
  function makes them (`export const createUser =
  createZentraOrchestratedAction({ ... })`), called with the arguments
  their type takes, a `FormData` parameter the form's. `<form action={create}>` posts the
  form to the action, which gets its `FormData`;
  `action={remove.bind(null, id)}` binds arguments, sent as JSON. After the
  action the browser goes back to the page, or where it `redirect()`s.
- `next/navigation`'s `notFound()`, `redirect()`, `permanentRedirect()`,
  `unstable_rethrow(e)` (in a `catch`, it throws again what `redirect()`
  or `notFound()` threw, and leaves the other errors caught);
  `next/headers`'s `cookies()` (get, set, delete) and `headers()`;
  `next/cache`'s `revalidatePath` and `revalidateTag` (every request
  renders anew); `next/link`'s `Link` (an `<a>`, which the client script
  follows without loading the page, see below) and `next/image`'s
  `Image` (an `<img>` of its `src` as it is, as Next.js writes one
  `unoptimized`, which it also takes; in a client component too).
  `import "./globals.css"` links the stylesheet in every page; a
  stylesheet of Tailwind CSS v4 is compiled as the app is built (see
  Tailwind CSS below). `next/font/google`'s fonts (`Poppins({ weight,
  subsets, variable })`) are native: `className`, `variable` and
  `style.fontFamily` as Next.js gives them, but no `@font-face` is
  written yet, so the page shows the fallback fonts.
- Each file's own names stay its own: the compiler renames those of the
  convention files apart, as the files of a program share their names
  otherwise, and diagnostics show them as written.

The compiler writes `BuildGonextApp(app *gonext.App)`, which registers
each file with the runtime. Each request runs in its own goroutine, and
a page's layouts, the page and their metadata render in parallel, the
layouts around a marker for their children, replaced once all are done;
the first error ends the rest through the context. Functions that change
module state run one at a time, as gode's other frameworks do; pages that
only read a database render in parallel.

### Client components

A file starting with `"use client"` holds client components, as in
Next.js: hooks (`useState`, `useEffect`, ...), event handlers, and any
npm package, run by React itself. The server never compiles them to Go;
in their place the program gets the components the file exports (named
with a capital letter), typed by their props. Where a server component
uses one, React renders it on the server, in a pool of goja runtimes, one
per CPU up to 8 (`GODE_ISLAND_RUNTIMES=N` sets how many; each holds React
and the components), so renders run in parallel, and the HTML goes inside a
`<gode-island>` with its props as JSON; the page then loads one script
that hydrates every island with React's `hydrateRoot`. The files only
client code imports go to the browser only. A `"use client"` file of a
workspace package (a module's components) is the app's as well: the
package's server code and the app's pages render its components, and
the browser's bundle has the file, its imports found from the package.
In a program that is not a Next.js app (a job that imports a module
that registers its pages), the components of such a file are functions
that throw when they render: the program renders no page.

- React and react-dom come from the app's `node_modules` (`npm install
  react react-dom`); godec bundles the components twice with esbuild,
  into `gode_client_ssr.js` (the server's render) and `gode_client.js`
  (served at `/_gonext/js/client-<hash>.js`, cached forever).
- Props cross as JSON: strings, numbers, booleans, arrays and objects of
  them. JSX given as a prop (`children`) is rendered on the server and
  shown as is. A `Date`, `Map`, `Set` or class instance is an error.
- A function prop holds a server action, as in Next.js: `save={saveNote}`
  or `toggle={toggleTask.bind(null, task.id)}`. The browser gets a
  reference, and calling it posts to the action: a `FormData` it is given
  is the form, other arguments follow those bound (as JSON). Then the
  browser shows the page the action redirected to; when it is the same
  page, or the action returned a value, the page as the server renders
  it now goes in place of what changed, as in Next.js: the client
  components keep their state and get their new props (gonext renders
  it whole, `X-Gonext-Refresh`). `router.refresh()` does the same.
- A client component may import server actions from a `"use server"`
  file, as in Next.js, also through other client components it imports:
  the browser's bundle gets, for each one the file
  exports, a function that posts to it, and none of the file's code or
  of what it imports; the file stays the server's.
  `<form action={fn}>`, `useTransition` and
  `startTransition` work with it. An action returning a value, as
  `async function add(prev: State, formData: FormData): Promise<State>`,
  gives its JSON to the call: React's `useActionState(action, initial)`
  shows it, and the page is refreshed in place. A form posting it without
  JavaScript is sent back to its page. Any other function given is an
  error, and so is a sync one.
- On a page with client components, `Link` (in server and client code;
  `replace` and `scroll={false}` too), `router.push`, `router.replace`
  and the browser's back and forward navigate as Next.js's router does:
  the page, asked for whole, goes in place of the one shown; the client
  components of the layouts both pages share keep their state, those of
  the page are made anew. A plain `<a>` loads the page. A server
  component's `<form action={serverAction}>` posts without loading the
  page too. A `Link` to a route handler loads it. In client code
  `useRouter()` has `push`, `replace`, `back`, `forward` and `refresh`
  (in place, as after an action). `useParams()` gives the route's dynamic params
  (`[...slug]` as an array); `usePathname()` and `useSearchParams()` read the URL the
  browser shows (before a middleware's rewrite), on the server too: client
  components render with the request, and the server components around
  them wait for them as for async components.
- A client component's render on the server is kept and given again for
  the same props and URL (up to 4096 renders), as React renders are pure;
  a render that reads `Date`, `Math.random`, `performance.now` or
  `crypto` is not kept. A component that changes module state while it
  renders, which React forbids, sees the kept render instead. So is one
  that throws rendered alone, as one reading a layout's provider, and
  the page its layouts' client components render again holding it (up
  to 64 MB of pages, by the hash of the page as composed): a page of the
  same data costs no render.
- React renders a client component after the server component that gave
  it, as in Next.js: the render lets go of the lock of the code that
  changes module state, so that the renders of requests at once run in
  parallel, in as many runtimes as they need (a render takes one that is
  free first). The server's bundle of React spreads objects natively and
  React's `renderToString` joins its chunks once: goja, unlike V8, copies
  a string each time it adds to it. `GODE_JS_PROFILE=FILE` writes, for
  ten seconds from the first render, a profile of the JavaScript of the
  renders in goja (`go tool pprof FILE`).
- A file's default export is imported by its name
  (`import Counter from "./Counter"` for `export default function
  Counter`), as the files of a program share their names.
- The client components of a package (a design system, as
  `@zentra-os/untitledui-design-system`) are the exported functions and
  consts (`export const Button = (props) => ...`, `forwardRef(...)`,
  `memo(...)`) named with a capital letter of its `"use client"` files,
  exported as declared or in an `export { Table, TableCard }` list, also
  as another component (`const TableBody = AriaTableBody`, `const Table =
  TableRoot as typeof TableRoot & {...}`); the members set on a component
  (`Table.Cell = TableCell`) and those of an object of components
  (`const TableCard = { Root, Header }`) are components too, written
  `<Table.Cell>` and `<TableCard.Root>`. Their props are typed by React's
  and other libraries' types, which gode does not read: they take any
  attribute, given to the component as JSON, and JSX given as a prop
  (`children`, `icon={<i/>}`) is shown as server HTML. The types such a
  file declares are the server's too, as a server file imports them with
  the component (`import { Console, type ConsoleProps }`, read as
  `ConsoleProps["messages"][number]`); each is resolved where it is used,
  so one of a UI library's types gode does not read is no error.
- The React components of npm packages, as the icons of
  `@untitledui/icons` or `lucide-react` (exports typed `FC<P>`,
  `ForwardRefExoticComponent<P>` and React's other types of components,
  also through aliases as `LucideIcon`), are client components too, also
  when a package of the workspace re-exports them (`export * from
  "@untitledui/icons"`). The bundle imports them from the package's own
  directory, which only the workspace package that depends on it may
  have.
- A client component can be given to another as a value, as
  `icon={Star}` or `items={[{ label, icon: Home }]}`: the browser, and
  the server's render, get the component. A server component given one,
  as an `icon: ComponentType<{ className?: string }>` (or `ElementType`),
  renders it with `<Icon className="size-4" />`: the client component it
  is, with those props, which are data (not JSX, children or a spread).
- Client components inside others (a server page writing
  `<Table><Table.Row><Table.Cell>` of client components) are one tree,
  which React renders and the browser hydrates at once, as in Next.js: the
  inner ones read the outer ones' context (react-aria's collections, a
  table's density), and their props cross once, not inside the HTML of
  each one around them. Text given as `children` is text, with no
  wrapping element; other server HTML is shown in a `<gode-slot>`.
- The client components of a page are of one tree with those of the
  layouts around it, as in Next.js: one that reads the context of a
  layout's provider (Zentra's `useZentraToast` inside the root layout's
  `ZentraToastProvider`) gets it. A component is rendered alone first; if
  it throws there, its element is marked, and gonext has the layouts'
  components rendered again holding the page's (their props carry them),
  failing the page with the error only if one is still marked. A
  component that threw so is not rendered alone again, to throw again:
  its element is marked at once, and the layouts' render holds it; one
  that no layout's component holds is rendered alone then, with the URL
  and params it had, and if it does not throw it is rendered alone first
  again.
- A page whose client components render in goja is slower than in
  Node.js when no render is kept: goja interprets the JavaScript that V8
  compiles, and Go's garbage collector runs through what React makes.
  `GOGC` trades memory for it, as in any Go program: in the measures of
  a page of a table, with each request of other data, `GOGC=400` gave a
  third more pages a second with 50 requests at once, and twice and a
  half the memory.
- `"ssrEngine": "v8"` in `gode.json` (or `GODE_SSR_ENGINE=v8`, or
  godec's `-ssr-engine v8`) renders client components on the server with
  V8, by cgo (`rogchap.com/v8go`), rather than goja: the same HTML, byte
  for byte, many times faster. In the measures of that page of a table,
  of other data each request, a page took 5 ms rather than 56 (Node.js:
  6), and 50 requests at once gave 730 pages a second rather than 90
  (Node.js: 210). The build needs a C compiler and C++ (cgo's, as
  `gcc`/`g++`), for the platform built for only: no cross builds without
  one for the target, nor `CGO_ENABLED=0`. The binary is some 37 MB
  larger, and each isolate (one a render at once, up to 8, as goja's
  runtimes, `GODE_ISLAND_RUNTIMES`) keeps a heap of its own: 8 took some
  800 MB, 4 some 550 MB, with 570 pages a second. An isolate's context
  has what goja's runtimes have, not V8's own: the program's `Intl`,
  which formats as Node.js (V8's ICU of that binding is older: `0 %` for
  `0%`), and neither `FinalizationRegistry` nor `WeakRef`, which hold
  what they are given until an event loop the isolate has not runs their
  callbacks (react-aria's `useId` registers each render's: memory grew
  without them gone). The binding builds V8 11, of 2023, and is no longer
  maintained; `tommie/v8go`, which is, builds with clang and libc++.
- A client component that a function without the request renders (a
  module package's page function, called from the app's page) reads the
  URL of the page or layout it is in (`usePathname()`); so does one of an
  npm package, which gode renders with the request, as it may read it.
- The browser's bundle, and the server's, take a package the config's
  `sources` names from those sources, as the program does, rather than
  from each copy `node_modules` links (pnpm makes one per set of peers):
  a module the app and its packages share is one, and so is a React
  context it holds.
- Client code reads `process.env` as Next.js gives it to the browser:
  `NODE_ENV`, and each `NEXT_PUBLIC_` variable as the build's environment
  has it; any other is `undefined`.
- A page whose middleware gives the request a `Content-Security-Policy`
  with a nonce (`NextResponse.next({ request: { headers } })`, as Zentra's
  `createNextContentSecurityPolicyBoundary` does) has the nonce on each of
  its scripts, as Next.js puts it on its own and React's.

### Tailwind CSS

A stylesheet that imports `tailwindcss` (or uses `@theme`, `@plugin`,
`@source`, `@utility`, `@custom-variant`, `@apply`) is compiled as
`@tailwindcss/postcss` compiles it in `next build`, without Node: the
compiler of the app's `tailwindcss` package (v4, JavaScript with no
native part) runs in goja as godec builds, and the browser gets its CSS.

- `@import` of `tailwindcss` and of packages' stylesheets (by their
  package.json's `exports`, the `style` condition and `"./styles/*"`
  patterns included, and the config's `sources`) and relative ones.
- `@plugin` (as `@tailwindcss/typography`, `tailwindcss-animate`,
  `tailwindcss-react-aria-components`) and `@config`: each bundled with
  esbuild and run in goja with the compiler; of Node's modules they read
  `util` and `path` (the parts plugins use).
- The class names are read from the app's directory and the `@source`s,
  `@source not` and `source(none)` or `source("dir")` on the import, as
  Tailwind's scanner reads them: runs of the characters class names have,
  square brackets (`w-[calc(100%-1rem)]`) and v4's parentheses
  (`bg-(--brand)`) kept whole. Directories named `node_modules`, `.git`,
  `.next`, `.gode`, `dist` and other build outputs are left out unless a
  `@source` names one; `.gitignore` is not read.
- When gode builds a copy of the app (`.gode/work`), the stylesheet and
  its `@source`s are read from the original directory.
- The CSS is written by esbuild for the browsers Tailwind v4 supports
  (Chrome 111, Safari 16.4, Firefox 128), its nesting flattened, and
  minified, where Tailwind uses Lightning CSS: the rules are the same,
  some values written otherwise (`.5em` for `0.5em`). Compiled stylesheets
  are kept for the build, by their inputs and the class names found.
- Not yet: `url()`s of assets in the CSS are left as written, and
  Tailwind v3's JavaScript config without `@config`.

### Streaming

`<Suspense fallback={...}>` of react, and a folder's `loading.tsx`
(a Suspense boundary around its page and nested layouts, inside its
layout), stream as React's `renderToReadableStream` does. Each boundary
renders in its own goroutine; one done when the rest of the page is goes
in place (`<!--$-->...<!--/$-->`), and one still rendering is sent as its
fallback (`<!--$?--><template id="B:0">`), its content following in the
same response, with React's own `$RC` script, as soon as it is done, in
the order boundaries finish. As in Next.js, `notFound()` or `redirect()`
before the page is sent gives a 404 or a redirect; after it, the status is
200: notFound shows the not-found page's content with a robots noindex,
redirect sends the browser on.

A component that renders an async component, or a `<Suspense>`, waits
for it: the compiler makes it async, as React lets a component be. A
child `{xs.map((x) => <Item x={x} />)}` whose callback renders an async
component renders its items at once (`await Promise.all`). A boundary's
content runs after the function around it returns, and takes the module
lock it needs itself.

A `Link` prefetches its page's loading state (the layouts and
`loading.tsx`) when it shows or the pointer is on it, and a client-side
navigation shows it until the page comes, as in Next.js; `prefetch={false}`
renders `data-gode-link="noprefetch"` and turns it off.

Parallel routes (`app/gallery/@side/page.tsx`, `@side/default.tsx`) are
props of the layout above them, of the slot's name; intercepting routes
in a slot (`@modal/(.)photo/[id]/page.tsx`, `(..)`, `(...)`) show over the
page a client-side navigation comes from, as Next.js's modals. A component
that returns only `null` (`default.tsx`) renders nothing.

A slot can have its own `layout.tsx` and `loading.tsx` at each segment.
For example, `@side/layout.tsx` wraps the side panel, and
`@side/item/[id]/loading.tsx` supplies its fallback while the item renders.
The layout at that same segment stays visible around the fallback. The
parent's `children` and other slots render independently. When a slot
falls back to its root `default.tsx`, only its root conventions apply.
Active slot layouts also contribute `metadata` and `generateMetadata`
to the document head. A title on the children page takes precedence.
Apps using these conventions need a GoNext runtime with `SlotBranch`
and, for an intercepted slot with its own segments, `InterceptBranch`.

Nested `@slot` folders, `route.ts` or `not-found.tsx` inside a slot,
and middleware rewrites to another host remain unsupported.

### Auth.js (next-auth)

`next-auth` 5, `next-auth/jwt` and `next-auth/providers/credentials` are
compiled natively, not run in goja: `NextAuth(config)` gives `handlers`
(`GET` and `POST` of `app/api/auth/[...nextauth]/route.ts`), `auth()`,
`signIn` and `signOut`, which speak Auth.js's protocol to the browser and
to `next-auth/react`:

```ts
import NextAuth from "next-auth"
import Credentials from "next-auth/providers/credentials"

export const { handlers, auth, signIn, signOut } = NextAuth({
  providers: [Credentials({ credentials: {}, authorize: async (c) => check(c) })],
  session: { strategy: "jwt" },
  callbacks: {
    jwt: async ({ token, user }) => { if (user?.role) token.role = user.role; return token },
    session: async ({ session, token }) => { if (session.user) session.user.role = token.role; return session },
  },
})
```

- `GET /api/auth/csrf`, `/providers`, `/session`, `POST
  /api/auth/callback/credentials` (with `X-Auth-Return-Redirect`, the
  `{ url }` next-auth/react reads; a failed `authorize` gives
  `?error=CredentialsSignin&code=credentials`), `/signout` and `/signin`,
  with the CSRF double-submit cookie, the callback URL cookie and the
  `authjs.*` cookie names (`__Secure-` on https), or the ones
  `config.cookies` names.
- The session is a JWT in a cookie, encrypted as Auth.js encrypts it
  (`dir` + `A256CBC-HS512`, its key derived by HKDF from the secret and the
  cookie's name, the `kid` Auth.js gives), split into chunks past 3936
  characters: a cookie gode writes reads in Node's Auth.js and the other
  way round, so the two can serve one app while it moves. The secret is
  `config.secret`, `AUTH_SECRET` or `NEXTAUTH_SECRET`; `AUTH_URL` sets the
  base path.
- `auth()` in a page, layout, route handler or server action gives the
  session (`null` without one); `signIn("credentials",
  formData)` or `{ email, password, redirectTo }` and `signOut({ redirectTo
  })` in a server action set and clear the cookie and redirect.
- `getToken({ req, secret })` of `next-auth/jwt` gives the claims of the
  request's session token, as Auth.js's does: of its cookie
  (`cookieName`, or `authjs.session-token`, `__Secure-` with
  `secureCookie`), its chunks joined, or else of an `Authorization:
  Bearer` header; `null` when there is none or it does not open with the
  secret (the first of a list that does) and `salt` (the cookie's name)
  or has expired. `raw` and a `decode` of its own are not supported.
- `declare module "next-auth" { interface Session { ... } interface User {
  ... } }` and `declare module "next-auth/jwt" { interface JWT { ... } }`, in
  any `.d.ts` of the app, add their properties to those types, read
  whether a file imports it or not.
- Only the credentials provider and JWT sessions are supported: OAuth
  providers, database sessions and adapters, and `authorized` in
  middleware are not. Without a `redirect` callback, a callback URL of
  another host goes to the app's origin, as in Auth.js.

## Go packages

A program can import any Go package, from the standard library or a
module, with a `go:` source; godec calls it directly, with no runtime in
between:

```ts
import { ToUpper, Cut } from "go:strings"
import { Sum256 } from "go:crypto/sha256"
import { EncodeToString } from "go:encoding/hex"
import { NewString, MustParse, UUID } from "go:github.com/google/uuid"
import { GenerateFromPassword, DefaultCost } from "go:golang.org/x/crypto/bcrypt@v0.48.0"

const id = NewString()
const hash = GenerateFromPassword("secreto", DefaultCost) // throws on error
const [key, value, found] = Cut("k=v", "=")
const u: UUID = MustParse(id)
console.log(u.String(), EncodeToString(Sum256("abc")))
```

godec reads the packages' types from the export data the go command
writes (`go get` in a scratch module, at the version after `@` or the
latest one that builds with the installed Go), and the modules they come
from go to `require` in gode_npm.json for the build. Values cross as:

| Go | TypeScript |
| --- | --- |
| `string`, `bool`, any integer or float (named too: `time.Duration`) | `string`, `boolean`, `number` |
| `[]byte`, `[N]byte` | `string` (its bytes) |
| `[]T`, `[N]T` | `T[]` |
| `any` / `error` | `unknown` / `Error` |
| `(T, error)` | `T`, and the error is thrown |
| `(T, bool)` | `T \| undefined` |
| `(A, B, ...)` | a tuple `[A, B, ...]` |
| a variadic `...T` | a rest parameter (`...xs` spreads) |
| any other type (`time.Time`, `*sql.DB`, `uuid.UUID`) | a Go value: call its methods, read its exported fields |

A Go type's name can be imported to annotate with it (`const t: Time`); a
struct its package passes by pointer is `*T` (`*strings.Replacer`),
others `T` (`time.Time`), and a value is assignable where Go would accept
it (an `*os.File` where an `io.Writer` is expected). Constants and
variables are read as values. `new T()` of a Go struct type makes its zero
value (`const b = new Builder()` is a `*strings.Builder`, which
`csv.NewWriter(b)` takes as an `io.Writer`). A Go function is called, not passed as a
value (wrap it in an arrow function), and functions whose parameters or
results have no counterpart (a channel, a func, an unnamed map) are
reported when imported.

## zod

`import { z } from "zod"` (or `import * as z from "zod"`) is not run in
JavaScript: the checker knows zod's API, and Go validates with a runtime
of its own (`internal/gen/zodrt`), which reports zod 4's issues: the same
codes, paths, properties in the same order and English messages, so
`JSON.stringify(error.issues)`, `error.message`, `flatten()` and
`z.prettifyError` print what zod prints.

```ts
const Task = z.object({
  title: z.string().trim().min(3, "El título necesita 3 letras"),
  done: z.boolean().default(false),
  tags: z.array(z.enum(["work", "home"])).max(3),
  email: z.email().optional(),
})
type Task = z.infer<typeof Task>

const r = Task.safeParse(JSON.parse(body))
if (!r.success) return r.error.flatten().fieldErrors.title?.[0]
```

A schema may read another, as itself or through a const object of
schemas and functions (`zp.requiredText` of `export const zp = {
requiredText, page } as const`, as a package of primitives exports
them), and may be written `schema as unknown as ZodType<string>`. It may
also call a function that returns a schema, `const requiredText = (max:
number) => z.string().trim().min(1).max(max)` or a `function` that returns
one, as `notes: requiredText(500).optional()`. An object may spread a
const of its file of `name: schema` properties, `z.object({ ...authFields,
email: z.string() })`: gode writes a copy of each property in place, a
property written after the spread replacing the one of its name.

Supported: `string`, `number`, `int`, `boolean`, `date`, `literal`,
`enum` (of strings written in place, or of a `string[]`; a value of the
program's own union of literals, `type Sort = "a" | "b"`, which gode reads
as a string, passes where its values are read, as
`z.enum(["a", "b"]).default(defaults.sort)`), `array`,
`object` (`strictObject`, `looseObject`), `record` (`z.record(z.string(),
value)`, a `Record<string, T>`, its keys read by the key schema; zod 3's
`z.record(value)` too), `union` (also of `z.string()`
and `z.date()` (also of a property, `z.object({ now: z.date() })`
parsing `{ now: new Date() }`), a `string | Date`, of a literal and an array, `"*" |
string[]`, of objects with a literal key, read and narrowed by it, and
with `z.null()` or `z.undefined()` among its options, `z.union([z.string(),
z.null(), z.undefined()])`, a `T | null` of the others),
`discriminatedUnion` (its issue for a key no option has is zod's:
`invalid_union` with zod 4, `invalid_union_discriminator` with zod 3),
`lazy(() => schema)`, of a schema that names itself (`const json:
z.ZodType<Json> = z.lazy(() => z.union([z.string(), ..., z.array(json),
z.record(json)]))`, as a JSON value's, read as it is, and whose type is
its annotation's), an object of keys known only as the program runs
(`z.object({ [config.databaseUrlEnvVar]: z.string(),
...config.envSchema.shape })`, of `envSchema: z.ZodObject<z.ZodRawShape>`,
which any object schema passes as, and `z.AnyZodObject`; its values a
`Record<string, unknown>` in the shape's order, a key given again taking
the first one's place; `schema.shape.assignmentId` of an object schema is
the schema of that property, as in `schema.extend({ assignmentId:
schema.shape.assignmentId.nullable() })`), `unknown`, `any`, `null`,
`undefined`, `preprocess`, the formats `email`, `url`, `uuid`, `guid` and
`ipv4`, and `z.coerce.string/number/boolean/date` (`date` reads its
input as `new Date(input)` does). Strings take `min`, `max`,
`length`, `nonempty`, `regex`, `includes`, `startsWith`, `endsWith`,
`lowercase`, `uppercase`, `trim`, `toLowerCase`, `toUpperCase`, and
`datetime` (with `offset`), and `date` (an ISO date, `YYYY-MM-DD`, of
a day there is); numbers
`min`/`gte`, `max`/`lte`, `gt`, `lt`, `int`, `positive`, `negative`,
`nonnegative`, `nonpositive`, `multipleOf`; arrays `min`, `max`, `length`,
`nonempty`; objects `strict`, `passthrough`, `strip`, `extend`, `pick`,
`omit`, `partial`. Every schema takes `optional`, `nullable`, `nullish`,
`default`, `array`, `or`, `refine` (with `message`, `path`, `abort`),
`superRefine((value, ctx) => ...)`, whose `ctx.addIssue` adds the
issues, `transform` (also `(value, ctx) => ...`, whose `ctx.addIssue({
code, message, path, fatal })` fails the value, a `fatal` one skipping
the refinements after it, and which returns `z.NEVER` then),
`pipe`, `parse` and `safeParse`. A message is a string or `{ message }`.
`z.infer`, `z.output` and `z.input` of `typeof Schema` name the types;
`e instanceof z.ZodError` tells the error apart in a `catch`.
A schema reads an object the program made (not one `JSON.parse` gave)
through its JSON, so a non-finite number in it reads as `null` and a
`Date` in it as its ISO string: `z.number().finite()` on `{ x: Infinity
}` itself fails as zod's, but nested in an object of a union with
`z.null()` reads as `null`.

Schemas pass to functions through zod's types, imported by name:
`ZodType<T>` (or `ZodSchema<T>`) is any schema that reads a `T`,
`ZodTypeAny` any schema (`ZodType<any>`, which passes as a `ZodType<T>`
of any `T`, as in TypeScript), and `output<S>`, `input<S>` and `infer<S>` what a
schema `S` reads, so a generic `parse<S extends ZodTypeAny>(schema: S):
output<S>` gives each call the type of its schema. `schema as unknown as
ZodType<string>` reads a schema as one of that type.

`import { z } from "zod/v3"` is zod 3's API, as zod 4 ships it: the same
schemas, with zod 3's issues (`invalid_string`, `invalid_enum_value`,
`invalid_literal`, `invalid_date`) and messages ("Required", "Expected
string, received number", "String must contain at least 3
character(s)"), and a union that reports its first option that read the
input's type; an object reads a key its input does not have as
`undefined`, as its schema does (`z.unknown()` takes it). A program may import both, as a package of zod 3 in a
program of zod 4: each schema has the issues of the zod whose `z` made
it, and the schemas made from it (`.optional()`, `.min()`, `.array()`)
too, also when a package of the workspace passes zod 3's `z` on and the
program imports zod 4's as `z` as well.

A schema passes where a Standard Schema is read (`StandardSchemaV1`, an
interface with a `"~standard"` property whose `validate` gives `{ value
}` or `{ issues }`), as zod's schemas implement it: `vendor` is `"zod"`,
`version` 1, and `validate` parses, giving the value read or the issues'
messages and paths. A generic `S extends StandardSchemaV1` inferred from
a schema reads what the schema does (`S["~standard"]["types"]`).

Not supported: the async methods, `z.tuple`, messages written as functions, and the issue
properties of `ctx.addIssue` other than `code`, `message`, `path` and
`fatal`.
`null` and `undefined` are told apart (`parse(undefined)` reports
"received undefined", `optional()` takes `undefined` and not `null`).
`url()` checks a scheme,
and a host for http(s), ws(s) and ftp, rather than the WHATWG parser.

## neverthrow

`import { ok, err, type Result } from "neverthrow"` is compiled natively,
as zod is: a `Result<T, E>` is a Go value that holds the value or the
error, and `ok(v)`, `err(e)`, `isOk`, `isErr`, `value` and `error` (after
`isOk`/`isErr`), `map`, `mapErr`, `andThen`, `orElse`, `match`, `unwrapOr`,
`_unsafeUnwrap` and `_unsafeUnwrapErr` do what neverthrow does. Where a
`Result` is expected, `ok(v)` and `err(e)` are checked against it, and the
branches of `c ? ok(a) : err(b)` make one `Result`, as do those of
`live ? parseMap(x) : parseRequests(x)`, Results of different values: one
of either, the union of the two objects (or `unknown`); `ok(undefined)` is a
`Result<void, E>`, also where no `Result` is expected (as the result of an
`andThen` callback), `Result<void, never>` there. A `Result<never, E>`,
of a helper that only fails (`invalidInput(m): Result<never,
AppError>`), passes as a `Result<T, Error>` of any `T`, and a
`Result<T, never>` as one of any error. A ternary with an async call in a
branch, `return n === 1 ? 1 : compare(id)` in an async function, or
`ResultAsync.fromPromise(v === 0 ? insert(r) : update(r, v), f)`, awaits
the branch it takes. `return r.orElse(() =>
okAsync([]))` of a function returning a `ResultAsync<string[], E>`: the
callback returns a Result of the value expected, so `[]` is a
`string[]`; where no type is expected, `r.orElse(() => okAsync([]))` of
a Result of a list makes `[]` of the list's elements. So is `okAsync([])` in a branch of a ternary whose other
branch is a Result of an array (`ids.length === 0 ? okAsync([]) :
repo.list(ids)`): an empty array of that one's elements. `ok(null)` or
`okAsync(null)` in a branch whose other branch is a Result of a value
(`row ? toRecord(row) : ok(null)`) makes both a Result of that value or
`null`, as TypeScript joins them.

A `ResultAsync<T, E>` is a promise of a `Result`. gode runs async code in
order, so it holds the `Result` it settles to: `okAsync(v)` and
`errAsync(e)` make one, a function or a port method may return one
without being `async`, and `await` gives its `Result` (`match` and
`unwrapOr` give their value). Its `map`, `mapErr`, `andThen` and `orElse`
give a `ResultAsync`, and their callback may return a `Result` or a
`ResultAsync` (`return errAsync(e)` beside `return r.map(...)`: the two
join). A `map` callback that returns only `undefined` gives a Result of
nothing, and one that returns an object literal where the function
returns `ResultAsync<Summary, E>` returns a `Summary`; an `andThen`
callback there returns a `Result` or `ResultAsync` of a `Summary`, so
`okAsync({ sent: true as const, token: null })` in one branch and
`.map(...)` of a string token in another are both of it. A
`Result<null, E>` (`ResultAsync.fromPromise(Promise.resolve(null), f)`)
passes as a `Result<T | null, E>`, a `Result` of a member of a union of
objects as one of the union (`Result<ClaimsV2, E>` as `Result<ClaimsV2 |
ClaimsV1, E>`), and a `Result` of a plain object as one of the object, or
the member, it is read as (`Result<{ sub; exp }, E>` as `Result<ClaimsV2
| ({ sub; exp } & { contractVersion?: 1 }), E>`, its value copied; not a
`ResultAsync`). `match((user) =>
user, () => null)` gives `User | null` (`undefined`: `User | undefined`).
`result.asyncAndThen(f)` chains a `Result` into one:

```ts
byId(id: string): ResultAsync<Item, Error> {
  const found = this.items.find((i) => i.id === id)
  return found === undefined ? errAsync(new NotFound(id)) : okAsync(found)
}

const renamed = await repo
  .byId(id)
  .andThen((item) => validate(name).map((n) => ({ ...item, name: n })))
  .andThen((item) => repo.save(item))
```

`ResultAsync.fromPromise(p, toError)` holds what the promise `p` resolves
to, or `toError` of the error it raises (nothing, of a `p.then(() =>
undefined)` returned as a `ResultAsync<void, E>`); `fromSafePromise(p)` one that
raises none; `ResultAsync.combine([a, b] as const)` the tuple of their
values, or the first error in their order (`combine(rs)` of an array,
the array of them; the Results must have one error type); and
`Promise.resolve(r)` of a `ResultAsync` is its `Result`.
`ok<T, E>(v)` and `err<T, E>(e)` are of the types written. `map` and
`match` may take callbacks that return nothing (`map(() => log())`, or
`(value) => value` of a `Result<void>`): a `Result<void>`, or nothing.
Async callbacks (`map(async (v) => ...)`), `fromThrowable`, `safeTry`
and `combine` are not supported yet.

Results in unions, as TypeScript holds them:

- `Result<T, E> | ResultAsync<T, E>`, also with a `Promise` of them
  (`type HandlerResult<T> = Result<T, Error> | ResultAsync<T, Error> |
  Promise<...>`), is one type, which Go holds as it holds either: a
  `Result` or a `ResultAsync` passes as it, and it reads as a
  `ResultAsync`. A method that returns one may be overridden by one that
  returns a `Result` that passes as it (`handle() { return ok(1) }`).
- A `Result` passes where an object type of its members is read (`{
  error?: E; isErr(): boolean; value?: T }`, a "result-like"): Go copies
  the one it holds into it. In a union the object stands for the
  `Result` too.
- `Result<T, E> | T`, `T` a primitive or an object type, is a union Go
  holds as `any`: `typeof x === "object"`, `"isErr" in x` (whether the
  member it holds has the property, which narrows the union) and
  `x as T` read it. `T | void` is `T | undefined`, and `T | never` is
  `T`. Such a union passes as the same union written of other names,
  `TenantContext | Result<Ok, Error>` of `{ ok: false; message: string }`
  where an `AnyContext<Ok>` of a `type Fail = { ok: false; message:
  string }` is read (also as an async function's result): Go copies each
  member as the member it is of the other.
- A generic function's `T` is inferred through unions as TypeScript
  infers it: each member of the argument against the member of the
  parameter that takes it (a `Result` a `Result`, an object the object
  type with its properties), the rest a bare `T`; through a `Promise`
  of a union and a generic alias of a union (`ResultLike<T>`); and from
  a zod schema passed as a `ZodType<T>`. A type argument written,
  `create<OkContext>(...)`, is not inferred again from the arguments.

`import { randomUUID } from "node:crypto"` is Go's `crypto/rand`: a
random UUID of version 4, also passed as a `() => string` (`deps.createId
?? randomUUID`), and so is Web Crypto's, `crypto.randomUUID()` or
`globalThis.crypto.randomUUID()`. `createHash(algorithm)` and `createHmac(algorithm, key)`
(md5, sha1, sha224, sha256, sha384, sha512) are Go's `crypto/sha256` and
the others: `update(text)` adds a string's UTF-8 bytes and returns the
hash, `digest("hex" | "base64" | "base64url" | "latin1")` its string.
They throw as Node's do, an algorithm read at run time that is not one
of them and a second digest, only where they can: a chain from
`createHash("sha256")` has no error to check. Node's `Buffer` is bytes:
`Buffer.from(text, encoding?)` and `buf.toString(encoding?)` in utf8,
base64, base64url, hex and latin1 (read leniently, as Node reads them,
invalid UTF-8 as U+FFFD), `buf.length`, `Buffer.byteLength(text,
encoding?)`; `randomBytes(n)` makes one, and `timingSafeEqual(a, b)`
compares two, throwing a RangeError of different lengths. Not supported
yet: `digest()` of a Buffer, `update` of a Buffer, the rest of `Buffer`
(`concat`, `subarray`, indexing) and of node:crypto (the ciphers).
`import { isDeepStrictEqual } from "node:util"`
compares values as Node does: the same properties in any order, of equal
values, numbers as `Object.is`.

`import { AsyncLocalStorage } from "node:async_hooks"` keeps a store for
the async code a call runs, as a unit of work keeps its transaction:
`storage.run(store, fn)` calls `fn`, an async function, and
`storage.getStore()` gives the store of the `run` it is called in, or
`undefined` outside of one, also in a function that is not async, after
its awaits, nested (the inner `run`'s), and in a timer set inside `run`.
Code that uses one takes the lock for writing, so the store read is that
of the code that runs: chains that interleave each read their own. Not
supported: `run` of a function that is not async, `enterWith`, `exit`,
`disable`, `AsyncResource` and the rest of node:async_hooks.

`import { pathToFileURL, fileURLToPath } from "node:url"` gives the
`file:` URL of a path, escaped as Node's, and the path of one; and
`import.meta.url`, `import.meta.filename` and `import.meta.dirname` are
of the module's file. A compiled program is one file, the executable,
which `process.argv[1]` names as Node's names the script it runs: of the
entry module (the file compiled, or the `index.ts` or `main.ts` of the
directory), `import.meta` is of the executable, so that
`import.meta.url === pathToFileURL(process.argv[1]).href` holds there,
as a job's "run if it is the entry point" reads.

A program compiled as package `main` also has `GodeProgramExit() int`,
for the `main` of a program that runs and ends, as a job (gode's
`"kind": "program"` writes it): it waits, as Node does before a program
ends, for the timers and the async work its module left pending, and
gives the code to exit with, `process.exitCode`'s, or 0.

## uuid

The npm package `uuid` is compiled to Go, not run in goja:

```ts
import { v4, v5, v7, validate, version, NIL } from "uuid"

const id = v7()                       // by time: sorts in the order made
const fixed = v5("zentra", v5.DNS)    // the same as Node gives
validate(input)                       // input: unknown
version(id)                           // 7; throws TypeError on a bad UUID
```

`v4` and `v7` are random (`v7` starts with the time in milliseconds and
counts up within one, as uuid 11 does), `v3` (MD5) and `v5` (SHA-1) hash a
name in a namespace (`v3.DNS`, `v5.URL` or a UUID), and `validate`,
`version`, `NIL` and `MAX` are uuid's. Options and buffers
(`v7({ msecs })`, `v4(undefined, buf)`), `v1`, `v6`, `parse` and
`stringify` are not supported.

## pino

The npm package `pino` is compiled to Go, not run in goja: a logger writes
a JSON line to stdout for each message at its level or above, as pino 10
does by default.

```ts
import pino, { type Logger, type LoggerOptions } from "pino"

const logger: Logger = pino({ name: "api", level: "debug" })
logger.info("listening")
logger.child({ requestId }).error({ err, operation }, "failed")
logger[level]({ durationMs }, "done")   // level: "info" | "warn" | ...
```

Lines are pino's, key for key: `level`, `time`, the `pid` and `hostname`
of `base` (or the `base` given, none for `base: null`), `name`, the
bindings of each child, the object's properties and `msg`. An `Error`, as
the object or under `err`, is written as pino's serializer writes it
(`type`, `message` and `stack` with their causes', then its own
properties), but its stack has no frames, as no `.stack` in gode
has. The options are `level`, `name`, `base`, `timestamp`
(`true`/`false`), `enabled`, `messageKey`, `errorKey` and `redact`
(paths, or `{ paths, censor, remove }`: `password`, `payload.token`,
`users[*].email`, `headers["x-api-key"]`, written as the censor, a string,
`"[Redacted]"` by default, or left out; a child's bindings are not
redacted); loggers have
the six level methods and `silent`, `child(bindings)`, `level` (read and
set; a child's is its parent's until set) and `isLevelEnabled`. The types
`Logger`, `LoggerOptions`, `Level`, `LevelWithSilent` and `Bindings` are
imported by name. Lines are written in order with the program's other
output, where pino's default stream writes them a moment later. A
format string with arguments (`info("%s ok", name)`), transports,
`destination`, serializers, a censor function, mixins and custom levels
are not supported.

## Prisma

A program that imports a client `prisma generate` wrote, as
`import { PrismaClient, Prisma, type Customer } from "../.generated/prisma/shop/index"`
(a directory with its `schema.prisma` and `index.d.ts`), does not run
Prisma's engine: gode reads the schema and writes the client in
TypeScript of its own, whose queries are Go (database/sql with
`github.com/lib/pq`, which godec lists in `gode_npm.json`). Only
PostgreSQL datasources are supported. The client's types may be passed
on by the files that import them, as a unit of work does: `export type {
PrismaClient }` of the import, again from a file that imports it from
there, and `export type PrismaClient = import("...").PrismaClient`, an
alias by its own name.

```ts
const prisma = new PrismaClient({ datasourceUrl: process.env.DATABASE_URL })
const ana = await prisma.customer.findUnique({
  where: { tenantId_email: { tenantId, email } },
  include: { orders: { include: { lines: true }, orderBy: { placedAt: "desc" } } },
})
await prisma.$transaction(async (tx) => {
  await tx.order.update({ where: { id }, data: { status: "PAID", total: new Prisma.Decimal("120.50") } })
})
const rows = await prisma.$queryRaw<Row[]>`SELECT ... WHERE "tenantId" = ${tenantId}`
```

Each call's result has the type Prisma gives it, from its `select`,
`include`, `omit` and `_count` (a model's row, the model's own type,
`AuditEvent`, of a query of no `select`, `omit` or `include`, so a
`toRecord(event: AuditEvent)` maps what `findMany()` gives, `| null` of `findFirst`
and `findUnique`, an array of `findMany`, `{ count }` of the `*Many`
writes, the keys asked of `aggregate`, `groupBy` and `count`), and
`Prisma.<Model>GetPayload<{ include: ... }>` names the same type, also of
a select or include written as a variable of the file (`{ select: typeof
rowSelect }`, of `const rowSelect = { ... } as const`), and
`Awaited<ReturnType<Db["order"]["upsert"]>>` is what the method gives
with no `select`: the row, `| null` of `findUnique`, an array of
`findMany`, a number of `count`, `{ count }` of the `*Many` writes. The objects match Prisma's, key for key: `DateTime` is a `Date`, `Decimal` a
`Prisma.Decimal` (`toString`, `toNumber`, `toFixed`, `toJSON`), `Json`
`unknown`, enums their string unions, which the client also exports as
objects (`Role.ADMIN`).

The delegates have `findMany`, `findFirst`, `findUnique` (and their
`OrThrow`), `create`, `createMany`, `createManyAndReturn`, `update`,
`updateMany`, `upsert`, `delete`, `deleteMany`, `count`, `aggregate` and
`groupBy`; `where` has `AND`/`OR`/`NOT`, compound uniques, the scalar
filters (`equals`, `not`, `in`, `notIn`, `lt`/`lte`/`gt`/`gte`,
`contains`/`startsWith`/`endsWith` with `mode: "insensitive"`, `has`,
`hasSome`, `hasEvery`, `isEmpty`) and the relation filters (`some`,
`none`, `every`, `is`, `isNot`); writes take the nested relation writes
(`connect`, `create`, `createMany`, `connectOrCreate`, `disconnect`,
`set`, `update`, `updateMany`, `upsert`, `delete`, `deleteMany`) and the
number and list operations (`increment`, `decrement`, `multiply`,
`divide`, `push`). Defaults made by the client (`cuid()`, `uuid()`,
`nanoid()`, `now()`, `@updatedAt`) are made by gode's. The client also has
`$transaction(async (tx) => ...)` with `isolationLevel`, `maxWait` and
`timeout`, and its array form, `$transaction([prisma.user.count(),
prisma.user.findMany()])`, whose queries of the client run one after
another in one transaction and give a tuple of their results; `$queryRaw`, `$executeRaw` (tagged, or of a `Prisma.sql`, with
`Prisma.join`, `Prisma.raw` and `Prisma.empty`), `$queryRawUnsafe`,
`$executeRawUnsafe`, `$connect` and `$disconnect`, and `Prisma.dmmf`
gives the schema's models and enums. Errors are thrown as Prisma's
classes (`Prisma.PrismaClientKnownRequestError` with its `code` and
`meta`: `P2002` with its `target`, `P2003`, `P2025`, ...).
`$extends({ query: { $allModels: { $allOperations({ model, operation,
args, query }) { ... } } } })` gives a client of the same connection whose
queries the extension sees first: it may change `args` (as
@zentra-os/db's tenant extensions set the `tenantId` of what is read and
written), throw, or return `query(args)`. A client extended twice runs its
extensions in the order they were added, as Prisma does, and a
transaction of an extended client keeps them. An array of
`$transaction` of other values than queries of its client (a list built
before), other extensions (`model`, `result`, `client`, and `query` of one
model or operation: `$extends` throws, naming the one it supports), `cursor`, `distinct` and middleware are not supported
yet.

## Workspaces (monorepos)

In a pnpm workspace (`pnpm-workspace.yaml`) or an npm/yarn one
(`"workspaces"` in the root package.json), an app's imports of the
workspace's packages are compiled with the program, as its own files, not
run as JavaScript:

```
pnpm-workspace.yaml
apps/api/src/app.ts         import { createItem } from "@acme/domain"
packages/domain/src/index.ts  export function createItem(...)
packages/contracts/src/index.ts
```

godec finds the package through the app's `node_modules` (the links pnpm
makes), and reads its entry from `exports` (a path, conditions, subpaths and
`./*`), `types`, `main` or `src/index.ts`, as long as it is TypeScript outside
any `node_modules`. It follows the package's relative imports and re-exports
(`export * from "./item.ts"`, `export { describe as d } from`,
`export { x }`), its default export, and the packages it imports in turn;
the npm packages these import are bundled from the package's own
`node_modules`. Each package's names are its own: two packages may both
declare a type `Item`, and errors name them as written, in the package's
file. Within a package each file is a module of its own, as in Node: two
files may declare the same private helper, or export the same name, and a
file reads its own, or that of the file it imports it from (`import {
describe as describeOrder } from "../orders/orders"`). A package whose entry is a client component file stays JavaScript,
and so does one that opts out with `"gode": { "native": false }` in its
package.json, which is then an npm package.

The same holds for a package of another checkout that the app links,
`"@zentra-os/core": "link:../../../zentra/packages/core"` (or `file:`): its
sources are at hand, so it is compiled with the program instead of run in
goja. Only packages installed into `node_modules`, as the registry's are,
stay npm packages; an app outside any workspace that links one compiles it
too.

A package installed from a registry with only its build (JavaScript and
`.d.ts`, as the published `@zentra-os/*` are) is compiled from its
TypeScript sources when the config names where they are, by package or by
scope:

```json
{
  "sources": {
    "@zentra-os/*": "../zentra/zentra-framework-base/packages/*",
    "@zentra-os/db": "../zentra/zentra-framework-adapters/packages/db"
  }
}
```

The longest `@scope/*` with a directory for the name is taken, so a scope
whose packages are in two checkouts names the one of each; relative
directories are the config's. Such a package is one of another checkout,
as a linked one.

A linked package was written for Node, not for gode, and may use what gode
does not compile yet (mapped types but over the keys of an object type). Then it runs
in goja, as it did before, and a warning (`GODE_BIND_006`) names the
package and its first error; the program is compiled again without it,
and the packages only it imported are not compiled either. Zentra's
`@zentra-os/core`, `@zentra-os/runtime-errors` and
`@zentra-os/domain-primitives` compile, with the `@zentra-os/result`
(neverthrow, zod 3), `@zentra-os/zod-primitives` and `uuid` it imports,
with no goja, and so do `@zentra-os/logs` (pino),
`@zentra-os/standard-schema`, `@zentra-os/integration-events` (its
inboxes, event registry, envelopes and unit of work) and
`@zentra-os/cqrs` (its command and query handler bases,
`ValidatedInput`), as Node runs them.

A function of such a package whose body holds what gode does not parse
yet (a setter in an object literal, for one) does not keep the package
from compiling: it is left out, calling it throws an `Error` that names
it, and a warning (`GODE_BIND_007`) says so. The program compiles when it
does not call it, as an app uses a part of a package written for Node.

The validation decorators of `@zentra-os/decorators` (from
`@zentra-os/decorators/validation`, or from the package's index) compile
too, with no goja, as `tsx` runs them:

```ts
@ZentraCommand("tasks.create")
export class CreateTaskCommand extends ValidatedCommand<CreateTaskInput> {
  @RequiredText title!: string
  @Optional @DateField() dueAt?: Date
  @EnumField(["low", "high"]) level!: string
}
const made = CreateTaskCommand.create(input) // Result<CreateTaskCommand, Error>
```

They change a class as the program runs, which Go does not, so gode
reads them where the program writes them, and compiles its own
`validation.ts` for the package's (the schemas, `create` and the errors
are Zentra's). A `@ZentraCommand`, `@ZentraQuery` or `@ZentraEntity`
class gets the zod 3 schema of its properties' decorators (`@RequiredText`,
`@Id`, `@ZodEmail`, `@BooleanField`, `@DateField` with its options,
`@Page`, `@PageSize`, `@PositiveInt`, `@NonNegativeInt`, `@OptionalText`,
`@NullableText`, `@SortField`, `@EnumField`, `@ArrayField`,
`@ObjectField`, `@RecordField`, `@ZodSchema`, with `@Optional` and
`@Nullable`), and of `@Refine`; `static create(input)` parses the input
(`input ?? {}` for a query) and gives a `ZentraZodValidationError` of its
issues, or the instance, whose `toPrimitives()` (and a command's
`toEntity()`, `commandName`; a query's `queryName`) is the data read.
`@PostProcess()` copies the data onto the instance and runs
`afterCreate()`; `@FactoryMethod` changes nothing. Such a class has no
constructor and no property but those its decorators read (and static
ones); one of them may have an initializer and no type, `@Page page = 1`,
which types it, as Zentra makes the instance without running it (the
decorator's schema gives the default); `ValidatedCommand<T>`'s `T` is the data's own shape (a type of
fewer properties is not supported yet). A property typed `T | null |
undefined` reads `undefined` as `null`, as gode holds both in one value.
On a class of none of the three, the decorators of its properties and
`@FactoryMethod` only record what such a class would read, as in Zentra:
the class runs as written.
Zentra's handler runtime compiles the same way, with no goja:

```ts
@ZentraRepository(alertRepositoryToken)
export class AlertRepositoryAdapter implements AlertRepositoryPort { ... }

@ZentraCommandHandler({ handles: CreateAlertCommand, id: "alerts.create-alert",
  inject: { repository: alertRepositoryToken } })
@Audited("alerts.create-alert", { command: { exclude: ["severity"] } })
export class CreateAlertCommandHandler extends ZentraCommandHandlerBase<CreateAlertCommand, AlertRecord> {
  constructor(private readonly repository: AlertRepositoryPort) { super() }
  ...
}

export const alertProviders = [AlertRepositoryAdapter, CreateAlertCommandHandler] as const
const made = await ZentraHandlerRuntime.run(CreateAlertCommandHandler, input,
  { providers: alertProviders, auditPublisher }) // Result<AlertRecord, Error>
```

gode compiles its own `decorators.ts`, `di-resolution.ts` and
`handler-runtime.ts` for the package's (its errors, tokens, metadata keys
and audit defaults are Zentra's). Where Zentra reads a class as the
program runs, gode writes what it reads into the program: a handler's
options get how to parse its input as the class it `handles`, how to run
it, and how to build it from its constructor's parameters by name; a
`@ZentraRepository`, `@ZentraAdapter`, `@ZentraStorage` or
`@ZentraPublisher` class gets how to build it; a module's lists of
providers, consts of an array literal of classes, provider objects
(`{ provide, useClass | useFactory | useValue, inject? }`) and spreads of
other lists, are lists of `ZentraProviderRegistration` when they hold a
provider object, are set as `providers`, are spread into such a list, or
are named `...providers` (or `...Providers`) in a file that imports
Zentra or of a package that depends on `@zentra-os/decorators`. A list of
classes only that is exported, or read other than as spread into a list
or as `providers` (`export const leaveCommandHandlers = [...] as
const`, spread into the module's providers and into its
`commandHandlers` both), keeps its own type, an array of its classes,
which each of them reads as its own; and
`ZentraHandlerRuntime.run(Handler,
...)` returns `ResultAsync<R, Error>` of the handler's own `R` (from
`ZentraCommandHandlerBase<C, R>`, `ZentraQueryHandlerBase<Q, R>` or the
`Result` its `execute` returns; `R` may be `void`, of a command that
gives no value). `run` resolves the handler's providers
(classes, `useClass`, `useValue`, `useFactory`, typed tokens, strings,
symbols, singletons and transient ones; an `inject` array or a named one,
whose names must follow the constructor's parameters, as in Zentra),
parses its input, runs it in a `ZentraLogService.run` with Zentra's log
context and, for an `@Audited` handler, publishes its audit entry (with
`auditContext` and `auditPublisher` or the defaults of
`configureZentraAuditRuntimeDefaults`, and `ZENTRA_AUDIT_SOURCE`,
`ZENTRA_AUDIT_DEFAULT_TENANT_ID`). Not supported yet: dotted paths in an
audit's `include`/`exclude` (a top-level name works), a `useFactory`
with named `inject` (its values are passed in the inject's order), a
destructured constructor or factory, building a handler with parameters
and no providers, and a handler passed as `options.handler`. Zentra 1's
`@zentra-os/decorators` (with no `persistence.ts`) works too: a module's
persistence is registered with `@zentra-os/db`'s `registerModulePersistence`,
and `@Audited` takes no `command` or `output` selection, as in Zentra 1.
`defineZentraPermissions` compiles from Zentra's own `permissions.ts`:
`alertPermissions.keys.view` is typed by the keys of the permissions it
was given.
The domain decorators (`@ZentraAggregateRoot`, `@ZentraValueObject`,
`@ZentraDomainRules` and their metadata readers) compile from Zentra's own
`ddd-decorators.ts` and `helpers.ts`, whose `toApiErrorResponse` makes a
Web `Response`.
The rest of the package's index compiles too, from Zentra's own files:
the page, component, API and event subscriber decorators and registries,
`ZentraRuntime` with its module manifest, and the metadata readers. Its
`handler-registry.ts` and `module-registry-factory.ts` read and build
classes as the program runs, so gode compiles its own in their place, as
with the handler runtime: `ZentraRuntime.fromModule(NotesModule)` finds
the handlers of a module and of the modules it imports, among its
`providers` and in its `commandHandlers`/`queryHandlers`, builds them
with the module's DI (a provider of the runtime's `providers` first) and
runs them by id (`runtime.command.execute("notes.create-note", input)`),
with Zentra's errors for a missing handler, one registered twice and a
class with no `@ZentraModule`. `define-cqrs`, which no Zentra app uses,
is not compiled yet.

A repository method of `@Transactional(options)` runs as Zentra runs it:
its body in `this.prisma.$transaction(async (tx) => ..., options)`, with
the transaction's options (`maxWait`, `timeout`), a commit when it
returns and a rollback when it throws. In the body, `this.prisma`'s
models (`this.prisma.resident.findFirst(...)`) are the transaction's,
and its `$` members (`$queryRaw`) the client's. Zentra routes them with a
`Proxy` of `this.prisma` and `AsyncLocalStorage`, which reach the methods
the body calls too; gode writes the method's own body with the
transaction's models, so another method it calls reads the client's.
`getTransactionalMethods` gives no names.

An exported const of a package file that the rest of it does not read,
made of names and literals (an index's `export const all = { a, b } as
const`, or `Object.assign(schema, { parseResult })` of such objects), is
compiled once the program uses it, with the files of the
names it holds; the functions it holds are checked once the variables
of other files they read are. A package's code may make and read the
Web's `Request` and `Response` (see the Web API above), and its types
name `typeof kinds` of `const kinds = ["page", "widget"] as const`.
A file a package only re-exports (`export { a } from "./a"`, `export *
from "./a"`) is read for the names it exports, and compiled once the
program uses one of them, as a bundler leaves out what is not used: a
package's index can re-export what gode does not compile yet, and the
program still compiles the parts it imports. A re-exported file that does
something when it loads (a statement that is not a declaration, a class
with decorators) is compiled with the file that re-exports it, as
JavaScript runs it then.
A generic function that is never called
is never checked, signature included, so a package's unused generic
helpers do not keep it from compiling. Of a package (of the workspace,
linked, or from sources), only the declarations the program reaches are
compiled, as a bundler leaves out the rest: a function nobody calls (a
Pub/Sub consumer an app does not use) is neither compiled nor checked,
and its errors are not reported; a file's server actions are kept, as the
browser calls them. `GODE_LINKED_ERRORS=1`
shows the errors of linked packages instead. A
package of the workspace is the program's own: the errors of what the
program uses are errors.

## Google Cloud Pub/Sub

`@google-cloud/pubsub`'s `PubSub` is compiled natively, without Node or
goja: `new PubSub({ projectId?, apiEndpoint? })` and
`pubsub.topic(name).publishMessage({ data?, json?, attributes?,
orderingKey? })` publish through Pub/Sub's REST API and give the
message's id. The project is `projectId`, else `PUBSUB_PROJECT_ID`,
`GCLOUD_PROJECT` or `GOOGLE_CLOUD_PROJECT`, else the credentials', else
the metadata server's. The credentials are Google's defaults:
`GOOGLE_APPLICATION_CREDENTIALS` (a service account's key), gcloud's
application default credentials (a user), or the metadata server on
Google Cloud; with
`PUBSUB_EMULATOR_HOST` (or `apiEndpoint`) set, the emulator, with none.
Errors are the library's: `5 NOT_FOUND: Resource not found
(resource=...)`. `subscription()` is not supported yet.

## npm packages

A program can import pure JavaScript npm packages:

```ts
import slugify from "slugify"
import dayjs from "dayjs"
import validator from "validator" // types from @types/validator
```

godec reads each package's own declarations (`types`, `typings` or
`exports` in its package.json, `index.d.ts`, or `@types/name`), or, for a
package published as TypeScript sources without declaration files (as
Zentra's are, `"exports": "./src/index.ts"`), its sources, `.ts` and `.tsx`,
whose bodies it skips; a declaration file beside a source wins. A function
of the sources without a return type returns an opaque value. Several files
of a program, or of a package compiled with it, may import the same export
of a package. A class of a package that extends `Error` has `name`,
`message` and `stack`; the program does not throw its instances yet (it
throws `new Error(e.message)`). godec follows
re-exports, `export =`, namespaces and `typeof` across files, and keeps what
gode can call: type parameters become their defaults or constraints, every
overload gode can represent is kept (a call picks the first that takes its
arguments, judging by their number and by the shape of literals, arrows
and names among them), trailing optional parameters of unsupported types are
left out, a rest parameter takes up to four arguments, and in parameters a
union keeps the members of its first kind (`options?: Options | string`
takes `Options`), and a function beside them. `Exclude`/`Extract` over literal unions, `X[keyof X]`,
`X["k"]`, interfaces that extend others, intersections (`A & B`; of
function types, overloads as `((key: K) => T[K]) & ((key: string) => T |
undefined)`, the last one that is not generic, which every call fits),
`Omit`/`Pick`/`Partial`/`Required`, mapped types (`{ [K in keyof X]?: ... }`, also
the program's own, as `{ readonly [K in keyof TKeys]: TKeys[K]["key"] }` of
a generic function's argument, an object type of its keys; a `Record<string,
string>` filled by key passes `as` one, also of literal keys, `{ readonly
[K in keyof T]: K }`),
`Parameters<F>`/`ReturnType<F>`, tuples as rest parameters and generic types
instantiated with their defaults are expanded. Tuples are kept as results,
parameters and elements (lodash's `partition` returns `[T[], T[]]`,
`toPairs` `[string, T][]`, `zip` `[A | undefined, B | undefined][]`), so
`const [adults, minors] = partition(users, (u) => u.age >= 18)` and the
`[key, value]` shorthand (`find(users, ["age", 27])`) work. `Uppercase<T>`
and its kin are `string`. An overload gode cannot call (lodash's
`identity(): undefined`), or an intersection of interfaces with methods,
is left out while others remain, and so is a method of a JavaScript object
whose values cannot cross (an error only if the program calls it).

Conditional types over a type parameter distribute over its members as in
TypeScript (`T extends null ? never : X` over `User | null` is `X` for
`User`), `Exclude`/`Extract` over type parameters are such conditional
types, `[T] extends [never]` compares element by element, and
`0 extends 1 & T` (the test for `any`) is false. An overload is picked by
the constraints of its type parameters too (`T extends null | undefined`,
`T extends (...args: any[]) => any`, `K extends keyof T`), and a parameter
typed as a guard takes only a guard. Together these make lodash's `chain`
work: `chain(users).filter((u) => u.age >= 18).map("name").value()`,
`.sortBy`, `.orderBy(...).head()`, `.groupBy(...).mapValues(...)`.

npm functions can be passed by name, as JavaScript passes them:
`filter(raw, isString)`, `partition(raw, isString)`, `map(words, kebabCase)`,
`sortBy(xs, identity)`. Each use becomes an arrow that calls the function
with as many of the callback's arguments as it takes, so overloads,
generics and conversions work as in a call, and a type guard carries over
(`filter(raw, isString)` is `string[]`).

An object type with a required property gode cannot represent (such as
marked's `tokens: Token[]`, a union of different objects) is read without
it: the program reads values of it that the package sends, but cannot build
them or pass them back. Declarations spread over files as in
`@types/lodash` are followed: `/// <reference path>`, module augmentation
(`declare module "../index" { ... }`), merged interfaces and namespaces, and
the methods of an `export =` const as named imports. Only the exports a
program imports are read.

A data type one package takes from another (`import type { Card } from
"cardkit"` in the declarations of `cardflow`) is the same type in both, as
in TypeScript: a `Card` from `cardkit` can be passed to `cardflow`'s
functions and the other way round. The declaration is recognized by its
file, with symbolic links resolved, so this holds for workspace packages
that pnpm links into each consumer's `node_modules`.

A union of objects that a property tells apart, a string literal or
`true`/`false`, is typed as in the program: Zentra's command results,

```ts
type ZentraJsonValue = string | number | boolean | null | ZentraJsonObject | readonly ZentraJsonValue[]
type ZentraCommandResult<TData extends ZentraJsonValue> =
  | { readonly ok: true; data: TData; warnings: readonly string[] }
  | { readonly ok: false; error: ZentraCommandError; warnings: readonly string[] }
```

are narrowed by `ok` (`if (r.ok) r.data.item.id else r.error.code`).
Values crossing from JavaScript are read as the member their property names.
A type that holds itself as data, such as `ZentraJsonValue` (a recursive JSON
type), is `unknown`, and an index signature over it, `ZentraJsonObject`, is a
`Record<string, unknown>`. As in TypeScript, `Result<{ item: InboxItem }>`
can be given where `Result<ZentraJsonValue>` or `Result<ZentraJsonObject>`
is expected: Go copies it into the other's members. The same goes for plain
objects with the same properties and for arrays and records of them, an
object that leaves out optional properties of the other (they are
undefined) or has one of them as a property that is there, an object
where a `Record` is expected, and a function returning a `Result` where
one returning another it passes as is expected: an object literal with
arrows given to a generic function, `run({ name, run: () => okAsync(1) })`
for `Input<T>`, is typed before `T` is known. A parameter that takes a value or an
array of values of its kind, as next/font's `weight: '400' | '500' |
Array<'400' | '500'>`, takes either, so `Poppins({ weight: ["400",
"500"], variable: "--font-poppins" })` is typed as it is in TypeScript.
A
const of data, such as `const emptyResult: Result<JsonObject>`, is read once
as its type.

What gode cannot represent as a Go value does not stop the build: it is an
opaque JavaScript value, `unknown`, and `godec` reports a `GODE_BIND_005`
warning naming it. This holds for:

- a parameter or result of a function none of whose overloads gode can
  read otherwise (a `RegExp`, declarations too large to read);
- a union of objects that no property tells apart, wherever a package's
  function takes or returns it, an imported type that is one, and a union
  of objects inside the data a function returns;
- an exported type or const gode cannot read.

The program passes such values back to the package's functions,
serializes them (`JSON.stringify`, `res.json`) or narrows them as any
`unknown`, so a result that one function returns can be given to another.
An opaque const is read from JavaScript once, as a function's result is.
Functions are not made opaque: a callback gode cannot pass is still an
error. Declaring the parts a program uses with `declare module` gives them
types again.

Generic functions keep the type parameters their parameters or result use,
and each call infers them from its arguments and from what its callbacks
return, or takes them from the call (`JSON5.parse<Config>(text)`, decoded
into `Config`) or their defaults, getting a wrapper of its own:

```ts
import { groupBy, sumBy, times } from "lodash-es"

const byTag = groupBy(items, (it) => it.tag) // Record<string, Item[]>
const total = sumBy(items, (it) => it.price)  // number
const squares = times(3, (i) => i * i)        // number[]
```

`ArrayLike<T>` and `{ [index: number]: T }` read as `T[]`. In a parameter, a
union of different types takes any of them, as dayjs's
`string | number | Dayjs` or `options?: Options | string`.

Functions typed by the names of properties are typed for each call, from
the property names it passes as string literals (or consts set to one):

```ts
import { get, pick, omit, map } from "lodash-es"

const name: string = get(user, "name")        // T[K]: string
const card = pick(user, "name", "age")       // Pick<User, "name" | "age">
const names: string[] = map(users, "name")
```

`keyof T`, `K extends keyof T`, `T[K]`, `Pick<T, K>`, `Omit<T, K>`,
`Partial<T>`, mapped types over `keyof T` and conditional types
(`T extends string ? A : B`) are resolved this way, once the call infers
`T`. A conditional branch gode cannot represent (`object`) leaves the
property out of a mapped type, so lodash's
`PartialShallow<T> = { [P in keyof T]?: T[P] extends object ? object : T[P] }`
matches by the properties that are not objects:

```ts
find(users, { age: 27 })
filter(users, { age: 31, active: false })
```

`infer` in a conditional type binds what the type has there:
`T extends (infer U)[] ? U : never` is the element of an array,
`T extends { data: infer D } ? D : T` a property's type, and
`T extends Box<infer U>` a generic interface's argument. As in TypeScript,
a conditional type over `T = X | null` is taken for `X` and for `null`, so
`T extends null | undefined ? never : T` is `X`. The program's own
conditional types are read so too, of the types they are given:
`type OkValueOf<T> = T extends ResultAsync<infer V, unknown> ? V : never`
is the value of a `ResultAsync`, `T extends Promise<infer U> ? U : T`
what a promise resolves to, and `T extends string ? "text" : "other"`
one of its branches.

A package's type guards (lodash's `isString(value): value is string`,
`isNil`) narrow as the program's do, and a callback typed
`(x: T) => x is S` picks `S` from the guard the program passes, so
`filter(values, (v): v is number => isNumber(v))` is a `number[]`. An
assertion function (`asserts v is string`) returns nothing and does not
narrow.

A misspelled property name is an error (`"nmae" is not a
property: expected "name" | "age"`), and so is a name in a string variable,
which could be any property. A type parameter that is not inferred is its
default, its constraint or `unknown`.

Generic interfaces and classes are instantiated by each use, as TypeScript
does: `box(5)` returns a `Box<number>`, `new List([1, 2])` is a
`List<number>` whose `map((x) => "n" + x)` gives a `List<string>`, and the
program can name them (`const b: Box<string> = box("hi")`). Type arguments
come from the arguments, from explicit ones (`new Queue<string>()`,
`f<number>(...)`, the others then being their defaults) or from the
declared type (`const q: Queue<number> = new Queue()`). Each instance is a
Go struct, or a JavaScript object, of its own; optional properties an
instance cannot pass to JavaScript are left out, and a type that nests
itself with growing arguments (`Nest<T> { inner?: Nest<T[]> }`) is an
error. A class merged with a namespace of option types (lru-cache's
`LRUCache` and `LRUCache.Options`) is the class. Exports it cannot
represent are left out with a reason, reported only if the program imports
them.

Plugins work as in Node. A function merged with a namespace (dayjs) is
called and has the namespace's functions too (`dayjs.extend(...)`,
`dayjs.unix(0)`); a result that is the function itself, for chaining
(marked's `use`), is void. A package's own function that gode cannot call,
as a plugin (`dayjs/plugin/relativeTime.js`, typed `PluginFunc`), is a value
of type `unknown` the program passes on to the package, and the members a
plugin's declarations add to the package's types (`declare module 'dayjs'
{ interface Dayjs { fromNow(): string } }`) are there once the program
imports the plugin. A module imported for its effects alone (`import
"dayjs/locale/es.js"`) runs, as in Node, and needs no types:

```ts
import dayjs from "dayjs"
import relativeTime from "dayjs/plugin/relativeTime.js"
import "dayjs/locale/es.js"

dayjs.extend(relativeTime)
dayjs.locale("es")
dayjs("2020-01-01").from(dayjs("2020-03-01")) // "hace 2 meses"
```

A `declare module` block in a `.d.ts` file next to the sources replaces a
package's declarations, for packages without types or to type what gode
skipped:

```ts
// src/npm.d.ts
declare module "slugify" {
  export type Options = { lower?: boolean, strict?: boolean }
  export default function slugify(text: string, options?: Options): string
}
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

A runtime runs one call at a time, as Node runs one JavaScript thread.
There are as many runtimes as CPUs, up to 8, each with the packages
loaded, so requests call packages in parallel; `GODE_JS_RUNTIMES=N` at
run time gives N (1 runs them as Node does, in one). A goroutine keeps to
one runtime, and the branches it starts (`Promise.all`, a `<Suspense>`
boundary's content) to its: the objects they make meet in their calls. An
object a package returns stays in the runtime that made it, and calls on
it run there. A module variable made from literals (`const md = new
Marked({ gfm: true })`) is made again in each runtime that uses it, and a
top-level call to a package with literal arguments, or with values of
packages (`configure({ locale: "es" })`, `dayjs.extend(relativeTime)`), runs
in each runtime when it starts, so each has the settings and plugins it
leaves. What a package keeps for itself between calls (a counter, a cache)
is each runtime's own: a program that counts on one package state across
requests runs with `GODE_JS_RUNTIMES=1`.

What crosses between Go and JavaScript: functions, objects with methods
(`export const x: { m(): T }`, namespaces), values made of primitives,
arrays, records, plain objects and `unknown` (`any` reads as `unknown`), and
JavaScript objects.

Classes, and interfaces with methods, are kept as JavaScript objects: the
program holds the object itself (a `*godeJSObject` in Go), calls its methods
with it as `this`, reads its properties and getters, and creates instances
with `new` when the class is exported. Chaining works as in JavaScript:

```ts
import dayjs from "dayjs"
import type { Dayjs } from "dayjs"
import { Marked } from "marked"

const next: Dayjs = dayjs("2026-12-07").add(1, "week").startOf("day")
console.log(next.format("YYYY-MM-DD"), next.year(), next.year(2020).year())
const html = await new Marked({ breaks: true }).parse("# hi")
```

Methods returning `this` return the class. Public static methods are called
on the class, as a value object's factory (`Title.create("x")`, whose
`label = "Título"` default makes `label` an optional string), and the public
properties a constructor's parameters declare (`private constructor(public
readonly value: string)`) are properties. Private members, generic methods
and members of unsupported types are left out (using one reports why). A `declare module` block can declare classes too. Objects
cross as themselves only directly, as a parameter, result or property, not
inside arrays or plain objects, and `===` compares Go wrappers, not
JavaScript identity.

Functions can be passed as callbacks, arrows or named functions alike:

```ts
import JSON5 from "json5"

const config = JSON5.parse(text, (key, value) => key === "port" ? 8080 : value)
emitter.on("sale", (p) => { total += p.price })
```

JavaScript's arguments are converted to the callback's parameter types
(it may take fewer than it is given, and an argument the package leaves out
is the zero value), and its result back. A callback may return one of
several types where its declaration says so, as marked's renderer methods
that return `string | false` (`false` falls back to marked's own output):

```ts
new Marked({
  renderer: { heading: (h) => (h.depth > 1 ? false : "<h1 class=\"top\">" + h.text + "</h1>\n") },
})
```

Go holds `null` and `undefined` as `nil`; a callback's `nil` result is
`undefined` when it is declared to return `T | undefined`, and otherwise
`null`. A callback that returns `unknown` or one of several types keeps the
two apart as written: `return undefined` and `c ? undefined : x` are
`undefined`, as qs's `filter` and lodash's `cloneDeepWith` expect, and
`null` is `null`, as json5's replacer expects. A callback may
throw: the error crosses the package as a JavaScript exception, which the
package can catch, and otherwise comes back as an error that `try/catch`
catches. A callback may call npm code again. Objects a callback receives
are copies, except JavaScript objects (classes), so changing them does not
change the package's values. A callback the package declares to return a
`Promise<T>`, as `@zentra-os/db`'s `executePaginatedQuery({ count: () =>
prisma.user.count(), findMany: ({ skip, take }) => ... })`, is an async
function of the program: the package gets a promise, resolved with what it
returns or rejected with what it throws, and it runs in the context of the
async call it was given to (an arrow that returns an async call, as `() =>
store.count()`, awaits it). Callbacks cannot take or return functions.

Functions in options objects are callbacks too, as properties or methods of
the object, of objects inside it, or of objects in its arrays:

```ts
import qs from "qs"

qs.stringify(order, { encoder: shout, sort: (a, b) => (a < b ? 1 : -1) })
new Formatter({ digits: 1, format: (n, d) => n + "!" + d })
```

A property or a parameter may also take a function or another value, as
js-yaml's `sortKeys?: boolean | ((a, b) => number)` or lodash's iteratees
(`((value: T) => unknown) | PropertyName | ...`): the program passes either.

```ts
sortBy(users, "age")
sortBy(users, (u) => u.name)
filter(users, "active")
```

```ts
new Marked({
  hooks: { preprocess: (md) => md.replace("{name}", "gode") },
  renderer: { heading: (h) => "<h" + h.depth + ">" + h.text + "</h" + h.depth + ">\n" },
})
dump(cfg, { sortKeys: true })
```

Such an object is built in JavaScript property by property, leaving out
those not set. The program can set these properties but not read them back,
and an optional property holding functions directly in an array or a
`Record` (`F[]`, `Record<string, F>`) is left out.
Functions returning `Promise<T>` are awaited; their promise must settle
without I/O. npm code has the timers (`setTimeout`, `setInterval`,
`setImmediate` and their `clear` functions) on a clock of its own: a call
runs them, in order of their time, until its promise settles, without
waiting (bcryptjs's `hash` and `compare` work in steps of `setTimeout`).
It has `URL` and `URLSearchParams` (parsed by Go's `net/url`, as the WHATWG
URL standard writes them) and `Intl`: `NumberFormat` and
`toLocaleString` as the program's own write numbers, of the locales of
Node's ICU (`es-UY`'s `$ 1.235` and `46%`, so a client component rendered
on the server shows what the browser renders); for `en` and `es`,
`DateTimeFormat` (the time zones of the system's tzdata; `dateStyle` and
`timeStyle` with the patterns, month names and 12- or 24-hour clock of
the locale's region, as `es-UY` writes `23/12/26, 2:31 p. m.`, so a page
rendered on the server hydrates in the browser), `PluralRules`,
`Collator` and `ListFormat`; not `Intl.Locale`. Packages are bundled from their browser builds when
they have one, and the runtime provides `crypto.getRandomValues` and
`crypto.randomUUID` (from Go's crypto/rand).

A function result of different kinds (validator's `normalizeEmail()`
returns `string | false`) is `unknown`, which the program narrows with
`typeof` or compares (`r === false`). Declarations that re-export
`"./add.ts"`, as date-fns does, are read from `add.d.ts`.

A `Date` crosses to and from a package as a JavaScript `Date`: alone, in
arrays and objects, as one of the types a parameter takes (dayjs's
`dayjs(date)`), and passed as `unknown` (date-fns's `isValid(date)`).
date-fns's `DateArg` (`Date | number | string`) is a `Date` inside
objects such as its `Interval`; `T["start"]` reads the property, and an
`infer D extends Date` that nothing binds is `Date`, so `format`,
`addDays`, `eachDayOfInterval`, `intervalToDuration`, `max`, `parse`,
`formatDistance` and the rest match Node.

Not supported yet: unions of different types inside the data a package
returns or a callback receives, tuples with rest elements (`[string, ...number[]]`) or JavaScript
objects in them, functions an npm package returns (`negate(isString)`),
a generic npm function stored without a type (`const up = toUpper`; give
it one),
literal types outside property names (`type Dir = "up" | "down"` is a string), classes as values
(passing a class itself), packages that need Node built-in modules
(`fs`, `crypto`, ...), and calls that can throw (npm functions among them)
inside an arrow stored as a value (`const h = (x) => slug(x)`). Objects of type
`unknown` that come back from a package keep their keys' order, and so do
records of a package's types and `unknown` properties, array and tuple
elements inside declared types.

npm code runs in one JavaScript runtime, one call at a time, as in Node.
