package prisma

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Prefix starts the names the client declares: the program's files share
// their names, and a file that imports PrismaClient, Prisma or a model's
// type reads them by these.
const Prefix = "Prisma__"

// ClientVersion is the version of Prisma's client gode's follows.
const ClientVersion = "6.19.3"

// Actions are the methods of a model's delegate.
var Actions = []string{"findMany", "findFirst", "findFirstOrThrow", "findUnique", "findUniqueOrThrow",
	"create", "createMany", "createManyAndReturn", "update", "updateMany", "updateManyAndReturn", "upsert",
	"delete", "deleteMany", "count", "aggregate", "groupBy"}

// DelegateName is the class of a model's delegate (prisma.customer).
func DelegateName(model string) string { return Prefix + model + "Delegate" }

// Property is the name of a model's delegate on the client: the model's,
// in lower camel case.
func Property(model string) string {
	if model == "" {
		return model
	}
	return strings.ToLower(model[:1]) + model[1:]
}

// tsScalar is the TypeScript of a scalar field's value.
func (s *Schema) tsScalar(f *Field, suffix string) string {
	var t string
	switch {
	case f.Kind == EnumK:
		e := s.enums[f.Type]
		parts := make([]string, len(e.Values))
		for i, v := range e.Values {
			parts[i] = strconv.Quote(v)
		}
		t = strings.Join(parts, " | ")
		if len(e.Values) > 1 && f.List {
			t = "(" + t + ")"
		}
	default:
		switch f.Type {
		case "String", "Bytes":
			t = "string"
		case "Int", "Float", "BigInt":
			t = "number"
		case "Boolean":
			t = "boolean"
		case "DateTime":
			t = "Date"
		case "Decimal":
			t = Prefix + "Decimal" + suffix
		case "Json":
			return "unknown"
		default:
			t = "unknown"
		}
	}
	if f.List {
		return t + "[]"
	}
	if f.Optional {
		return t + " | null"
	}
	return t
}

// Client is the TypeScript of the client of the schema: its PrismaClient,
// the model's types and delegates, and the names of the Prisma namespace,
// all named with Prefix. schemaJSON is the schema the runtime reads.
func Client(s *Schema) string {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	js, _ := json.Marshal(s)
	w("// The Prisma client of a schema.prisma, as gode compiles it: its queries\n")
	w("// run in Go, on database/sql. gode writes this file.\n\n")
	w("const %sschema = %s\n\n", Prefix, strconv.Quote(string(js)))
	for _, e := range s.Enums {
		quoted := make([]string, len(e.Values))
		fields := make([]string, len(e.Values))
		vals := make([]string, len(e.Values))
		for i, v := range e.Values {
			quoted[i] = strconv.Quote(v)
			fields[i] = fmt.Sprintf("readonly %s: %q", v, v)
			vals[i] = fmt.Sprintf("%s: %q", v, v)
		}
		w("export type %s%s = %s\n", Prefix, e.Name, strings.Join(quoted, " | "))
		w("export const %s%s: { %s } = { %s }\n\n", Prefix, e.Name, strings.Join(fields, "; "), strings.Join(vals, ", "))
	}
	for _, m := range s.Models {
		w("export interface %s%s {\n", Prefix, m.Name)
		for _, f := range m.Scalars() {
			w("  %s: %s\n", f.Name, s.tsScalar(f, ""))
		}
		w("}\n\n")
		var fields []string
		for _, f := range m.Fields {
			if !f.Ignored {
				fields = append(fields, f.Name)
			}
		}
		// The inputs of queries, which the program names to annotate
		// what it builds: one type of the fields, as unknown, for all.
		w("export interface %s%sInput {\n", Prefix, m.Name)
		for _, x := range append([]string{"AND", "OR", "NOT", "_count"}, uniqueKeys(m)...) {
			w("  %s?: __GodeJSON\n", x)
		}
		for _, f := range fields {
			w("  %s?: __GodeJSON\n", f)
		}
		w("}\n")
		for _, n := range []string{"WhereInput", "WhereUniqueInput", "CreateInput", "UncheckedCreateInput", "CreateManyInput", "UpdateInput", "UncheckedUpdateInput",
			"UpdateManyMutationInput", "UncheckedUpdateManyInput", "OrderByWithRelationInput", "Select", "Include", "Omit"} {
			w("export type %s%s%s = %s%sInput\n", Prefix, m.Name, n, Prefix, m.Name)
		}
		for _, n := range []string{"FindManyArgs", "FindFirstArgs", "FindUniqueArgs", "CreateArgs", "CreateManyArgs", "UpdateArgs",
			"UpdateManyArgs", "UpsertArgs", "DeleteArgs", "DeleteManyArgs", "CountArgs", "AggregateArgs", "GroupByArgs", "DefaultArgs"} {
			w("export type %s%s%s = %sArgs\n", Prefix, m.Name, n, Prefix)
		}
		// GetPayload<{ include: ... }>: the checker reads its argument.
		w("export type %s%sGetPayload<S> = %s%s\n", Prefix, m.Name, Prefix, m.Name)
		w("export type %s%sScalarFieldEnum = %s\n\n", Prefix, m.Name, quotedNames(m.Scalars()))
		// The delegate: the model's, whose methods the checker types by
		// their arguments.
		w("export class %s extends %sDelegate {\n  constructor(h: number, hooks: %sPrismaQueryHook[]) {\n    super(h, %q, hooks)\n  }\n}\n\n", DelegateName(m.Name), Prefix, Prefix, m.Name)
	}
	// A query extension, $extends({ query: { $allModels: {
	// $allOperations } } }): what it is called with, and the extensions of
	// a client, each called with the query of the next (the first one
	// registered runs first, as Prisma's do), the last one's running it.
	w("export interface %[1]sPrismaQueryParams {\n  model?: string\n  operation: string\n  args: Record<string, unknown>\n  query: (args: Record<string, unknown>) => unknown\n}\n", Prefix)
	w("export type %[1]sPrismaQueryHook = (params: %[1]sPrismaQueryParams) => unknown\n\n", Prefix)
	w("export class %sDelegate {\n", Prefix)
	w("  constructor(private readonly h: number, private readonly model: string, private readonly hooks: %sPrismaQueryHook[]) {}\n", Prefix)
	for _, a := range Actions {
		w("  async %s<T>(args?: __GodeJSON): Promise<T> {\n", a)
		w("    try {\n")
		w("      if (this.hooks.length > 0) {\n        return __godePrismaAs<T>(await this.hooked(%q, args))\n      }\n", a)
		w("      return __godePrismaQuery<T>(this.h, this.model, %q, args)\n", a)
		w("    } catch (e) {\n      throw %serror(e)\n    }\n  }\n", Prefix)
	}
	w(`  private async hooked(operation: string, args?: __GodeJSON): Promise<unknown> {
    const h = this.h
    const model = this.model
    let query = (a: Record<string, unknown>): unknown => __godePrismaQuery<unknown>(h, model, operation, a)
    for (let i = this.hooks.length - 1; i >= 0; i--) {
      const hook: %[1]sPrismaQueryHook = this.hooks[i]
      const next = query
      query = (a: Record<string, unknown>): unknown => hook({ model, operation, args: a, query: next })
    }
    return query(__godePrismaArgs(args))
  }
`, Prefix)
	w("}\n\n")
	w(`export interface %[1]sArgs {
  where?: __GodeJSON
  data?: __GodeJSON
  select?: __GodeJSON
  include?: __GodeJSON
  omit?: __GodeJSON
  orderBy?: __GodeJSON
  cursor?: __GodeJSON
  take?: number
  skip?: number
  distinct?: __GodeJSON
  create?: __GodeJSON
  update?: __GodeJSON
  by?: __GodeJSON
  having?: __GodeJSON
  skipDuplicates?: boolean
  _count?: __GodeJSON
  _avg?: __GodeJSON
  _sum?: __GodeJSON
  _min?: __GodeJSON
  _max?: __GodeJSON
}

export class %[1]sDecimal {
  readonly d: string
  constructor(value: string | number) {
    let s = typeof value === "number" ? String(value) : value.trim()
    if (s.includes(".") && !s.includes("e") && !s.includes("E")) {
      while (s.endsWith("0")) s = s.slice(0, -1)
      if (s.endsWith(".")) s = s.slice(0, -1)
    }
    this.d = s === "-0" ? "0" : s
  }
  toString(): string {
    return this.d
  }
  toJSON(): string {
    return this.d
  }
  toNumber(): number {
    return Number(this.d)
  }
  valueOf(): string {
    return this.d
  }
  toFixed(digits?: number): string {
    return Number(this.d).toFixed(digits ?? 0)
  }
}

export class %[1]sSql {
  readonly strings: string[]
  readonly values: unknown[]
  constructor(rawStrings: readonly string[], rawValues: readonly unknown[]) {
    const strings: string[] = [rawStrings[0] ?? ""]
    const values: unknown[] = []
    for (let i = 0; i < rawValues.length; i++) {
      const v = rawValues[i]
      const next = rawStrings[i + 1] ?? ""
      if (v instanceof %[1]sSql) {
        strings[strings.length - 1] = strings[strings.length - 1] + (v.strings[0] ?? "")
        for (let j = 0; j < v.values.length; j++) {
          values.push(v.values[j])
          strings.push(v.strings[j + 1] ?? "")
        }
        strings[strings.length - 1] = strings[strings.length - 1] + next
      } else {
        values.push(v)
        strings.push(next)
      }
    }
    this.strings = strings
    this.values = values
  }
  get text(): string {
    let out = this.strings[0] ?? ""
    for (let i = 1; i < this.strings.length; i++) {
      out = out + "$" + String(i) + this.strings[i]
    }
    return out
  }
  get sql(): string {
    return this.strings.join("?")
  }
}

export function %[1]ssql(strings: readonly string[], ...values: __GodeJSON[]): %[1]sSql {
  return new %[1]sSql(strings, values)
}

export function %[1]sraw(value: string): %[1]sSql {
  return new %[1]sSql([value], [])
}

export function %[1]sjoin(values: readonly __GodeJSON[], separator?: string, prefix?: string, suffix?: string): %[1]sSql {
  if (values.length === 0) {
    throw new TypeError("Expected `+"`join([])`"+` to be called with an array of multiple elements, but got an empty array")
  }
  const sep = separator ?? ","
  const strings: string[] = [prefix ?? ""]
  for (let i = 1; i < values.length; i++) {
    strings.push(sep)
  }
  strings.push(suffix ?? "")
  return new %[1]sSql(strings, values)
}

export const %[1]sempty: %[1]sSql = new %[1]sSql([""], [])

export class %[1]sPrismaClientKnownRequestError extends Error {
  readonly code: string
  readonly meta: Record<string, unknown> | undefined
  readonly clientVersion: string
  constructor(message: string, options: { code: string; clientVersion: string; meta?: Record<string, unknown> }) {
    super(message)
    this.name = "PrismaClientKnownRequestError"
    this.code = options.code
    this.meta = options.meta
    this.clientVersion = options.clientVersion
  }
}

export class %[1]sPrismaClientInitializationError extends Error {
  readonly clientVersion: string
  readonly errorCode: string | undefined
  constructor(message: string, clientVersion: string, errorCode?: string) {
    super(message)
    this.name = "PrismaClientInitializationError"
    this.clientVersion = clientVersion
    this.errorCode = errorCode
  }
}

export class %[1]sPrismaClientValidationError extends Error {
  readonly clientVersion: string
  constructor(message: string, options: { clientVersion: string }) {
    super(message)
    this.name = "PrismaClientValidationError"
    this.clientVersion = options.clientVersion
  }
}

export class %[1]sPrismaClientUnknownRequestError extends Error {
  readonly clientVersion: string
  constructor(message: string, options: { clientVersion: string }) {
    super(message)
    this.name = "PrismaClientUnknownRequestError"
    this.clientVersion = options.clientVersion
  }
}

// The errors of the runtime, as Prisma's.
function %[1]serror(e: unknown): Error {
  if (!(e instanceof Error)) {
    return new Error(String(e))
  }
  if (!e.message.startsWith("PRISMA\u001f")) {
    return e
  }
  const parts = e.message.split("\u001f")
  const kind = parts[1] ?? ""
  const code = parts[2] ?? ""
  const message = parts.slice(4).join("\u001f")
  if (kind === "init") {
    return new %[1]sPrismaClientInitializationError(message, %[2]q, code)
  }
  const meta = parts[3] === "null" ? undefined : (JSON.parse(parts[3] ?? "{}") as Record<string, unknown>)
  return new %[1]sPrismaClientKnownRequestError(message, { code, clientVersion: %[2]q, meta })
}

export interface %[1]sNullType {
  readonly __godePrismaNull: string
}
export const %[1]sJsonNull: %[1]sNullType = { __godePrismaNull: "JsonNull" }
export const %[1]sDbNull: %[1]sNullType = { __godePrismaNull: "DbNull" }
export const %[1]sAnyNull: %[1]sNullType = { __godePrismaNull: "AnyNull" }
export type %[1]sJsonValue = unknown
export type %[1]sInputJsonValue = unknown
export type %[1]sJsonObject = Record<string, unknown>
export type %[1]sInputJsonObject = Record<string, unknown>
export type %[1]sJsonArray = unknown[]
export type %[1]sInputJsonArray = unknown[]
export type %[1]sNullableJsonNullValueInput = unknown
export type %[1]sPrismaPromise<T> = Promise<T>
export type %[1]sTransactionIsolationLevel = "ReadUncommitted" | "ReadCommitted" | "RepeatableRead" | "Serializable"
export const %[1]sTransactionIsolationLevel: {
  readonly ReadUncommitted: "ReadUncommitted"
  readonly ReadCommitted: "ReadCommitted"
  readonly RepeatableRead: "RepeatableRead"
  readonly Serializable: "Serializable"
} = { ReadUncommitted: "ReadUncommitted", ReadCommitted: "ReadCommitted", RepeatableRead: "RepeatableRead", Serializable: "Serializable" }
export const %[1]sprismaVersion: { readonly client: string } = { client: %[2]q }

export interface %[1]sTransactionOptions {
  maxWait?: number
  timeout?: number
  isolationLevel?: string
}

export interface %[1]sPrismaClientOptions {
  datasourceUrl?: string
  datasources?: { db?: { url?: string } }
  log?: unknown
  errorFormat?: string
  transactionOptions?: %[1]sTransactionOptions
}

`, Prefix, ClientVersion)
	w(dmmf(s))
	// The client.
	w("export class %sPrismaClient {\n", Prefix)
	for _, m := range s.Models {
		w("  readonly %s: %s\n", Property(m.Name), DelegateName(m.Name))
	}
	w("  private readonly h: number\n")
	w("  private readonly hooks: %sPrismaQueryHook[]\n", Prefix)
	w("  constructor(options?: %[1]sPrismaClientOptions, handle?: number, hooks?: %[1]sPrismaQueryHook[]) {\n", Prefix)
	w("    this.h = handle ?? __godePrismaOpen(%sschema, options?.datasourceUrl ?? options?.datasources?.db?.url ?? \"\")\n", Prefix)
	w("    this.hooks = hooks ?? []\n")
	for _, m := range s.Models {
		w("    this.%s = new %s(this.h, this.hooks)\n", Property(m.Name), DelegateName(m.Name))
	}
	w("  }\n")
	// $extends({ query: { $allModels: { $allOperations } } }): a client
	// of the same connection whose queries the extension sees first.
	// Another extension throws, not to be left out unseen.
	w("  $extends(...extensions: unknown[]): %[1]sPrismaClient {\n    const hook = __godePrismaHook<%[1]sPrismaQueryHook>(extensions[0])\n    if (hook === null) {\n      throw new Error(\"gode: this Prisma extension is not supported; only $extends({ query: { $allModels: { $allOperations } } }) is\")\n    }\n    return new %[1]sPrismaClient(undefined, this.h, [...this.hooks, hook])\n  }\n", Prefix)
	w(`  async $connect(): Promise<void> {}
  async $disconnect(): Promise<void> {}
  async $transaction<R>(fn: (tx: %[1]sPrismaClient) => Promise<R>, options?: %[1]sTransactionOptions): Promise<R> {
    let h = 0
    try {
      h = __godePrismaBegin(this.h, options)
    } catch (e) {
      throw %[1]serror(e)
    }
    const tx = new %[1]sPrismaClient(undefined, h, this.hooks)
    let rolledBack = false
    try {
      return await fn(tx)
    } catch (e) {
      rolledBack = true
      __godePrismaEnd(h, false)
      throw %[1]serror(e)
    } finally {
      if (!rolledBack) {
        __godePrismaEnd(h, true)
      }
    }
  }
  async $queryRaw<T = unknown>(query: __GodeJSON, ...values: __GodeJSON[]): Promise<T> {
    const q = query instanceof %[1]sSql ? query : new %[1]sSql(query as string[], values)
    try {
      return __godePrismaRaw<T>(this.h, q.text, q.values, false)
    } catch (e) {
      throw %[1]serror(e)
    }
  }
  async $executeRaw(query: __GodeJSON, ...values: __GodeJSON[]): Promise<number> {
    const q = query instanceof %[1]sSql ? query : new %[1]sSql(query as string[], values)
    try {
      return __godePrismaRaw<number>(this.h, q.text, q.values, true)
    } catch (e) {
      throw %[1]serror(e)
    }
  }
  async $queryRawUnsafe<T = unknown>(query: string, ...values: __GodeJSON[]): Promise<T> {
    try {
      return __godePrismaRaw<T>(this.h, query, values, false)
    } catch (e) {
      throw %[1]serror(e)
    }
  }
  async $executeRawUnsafe(query: string, ...values: __GodeJSON[]): Promise<number> {
    try {
      return __godePrismaRaw<number>(this.h, query, values, true)
    } catch (e) {
      throw %[1]serror(e)
    }
  }
}

export type %[1]sTransactionClient = %[1]sPrismaClient
`, Prefix)
	return b.String()
}

func quotedNames(fields []*Field) string {
	parts := make([]string, len(fields))
	for i, f := range fields {
		parts[i] = strconv.Quote(f.Name)
	}
	if len(parts) == 0 {
		return "never"
	}
	return strings.Join(parts, " | ")
}

func uniqueKeys(m *Model) []string {
	var out []string
	for _, u := range m.Uniques {
		if len(u.Fields) > 1 {
			out = append(out, u.Name)
		}
	}
	return out
}

// dmmf is Prisma.dmmf: the datamodel's models and fields, as Prisma's
// client gives it (what @zentra-os/db's tenant extension reads).
func dmmf(s *Schema) string {
	var b strings.Builder
	b.WriteString("export interface " + Prefix + "DMMFField {\n  name: string\n  kind: string\n  type: string\n  isList: boolean\n  isRequired: boolean\n  isId: boolean\n  isUnique: boolean\n  relationName: string | undefined\n  relationFromFields: string[] | undefined\n  relationToFields: string[] | undefined\n}\n")
	b.WriteString("export interface " + Prefix + "DMMFModel {\n  name: string\n  dbName: string | null\n  fields: " + Prefix + "DMMFField[]\n}\n")
	b.WriteString("export const " + Prefix + "dmmf: { datamodel: { models: " + Prefix + "DMMFModel[]; enums: { name: string; values: { name: string }[] }[] } } = {\n  datamodel: {\n    models: [\n")
	relName := func(m *Model, f *Field) string {
		if f.Relation != nil && f.Relation.Name != "" {
			return f.Relation.Name
		}
		names := []string{m.Name, f.Type}
		sort.Strings(names)
		return names[0] + "To" + names[1]
	}
	for _, m := range s.Models {
		dbName := "null"
		if m.DBName != m.Name {
			dbName = strconv.Quote(m.DBName)
		}
		b.WriteString("      { name: " + strconv.Quote(m.Name) + ", dbName: " + dbName + ", fields: [\n")
		for _, f := range m.Fields {
			if f.Ignored {
				continue
			}
			kind := f.Kind
			rn, from, to := "undefined", "undefined", "undefined"
			if f.Kind == Object {
				rn = strconv.Quote(relName(m, f))
				from, to = "[]", "[]"
				if f.Relation != nil && len(f.Relation.Fields) > 0 {
					from = jsList(f.Relation.Fields)
					to = jsList(f.Relation.References)
				}
			}
			fmt.Fprintf(&b, "        { name: %q, kind: %q, type: %q, isList: %t, isRequired: %t, isId: %t, isUnique: %t, relationName: %s, relationFromFields: %s, relationToFields: %s },\n",
				f.Name, kind, f.Type, f.List, !f.Optional, f.ID, f.UniqueF, rn, from, to)
		}
		b.WriteString("      ] },\n")
	}
	b.WriteString("    ],\n    enums: [\n")
	for _, e := range s.Enums {
		vals := make([]string, len(e.Values))
		for i, v := range e.Values {
			vals[i] = "{ name: " + strconv.Quote(v) + " }"
		}
		b.WriteString("      { name: " + strconv.Quote(e.Name) + ", values: [" + strings.Join(vals, ", ") + "] },\n")
	}
	b.WriteString("    ],\n  },\n}\n\n")
	return b.String()
}

func jsList(xs []string) string {
	q := make([]string, len(xs))
	for i, x := range xs {
		q[i] = strconv.Quote(x)
	}
	return "[" + strings.Join(q, ", ") + "]"
}

// Node is a select, include or other argument of a query, as the checker
// reads it from the program: an object's keys in order, with their
// values; True for true (or a value it cannot read, as a boolean).
type Node struct {
	Keys []string
	Vals map[string]*Node
	True bool
	// List holds the elements of an array (by: ["a", "b"]), Str a string.
	List []*Node
	Str  string
}

// Get is the value of a key, nil if none (or false).
func (n *Node) Get(k string) *Node {
	if n == nil {
		return nil
	}
	return n.Vals[k]
}

func (n *Node) on() bool { return n != nil && (n.True || n.Vals != nil) }

// Payload is the TypeScript type of what action of model gives for its
// arguments, args (nil for none). suffix is that of the program's names
// of the client (a workspace package's).
func (s *Schema) Payload(model, action string, args *Node, suffix string) string {
	m := s.models[model]
	if m == nil {
		return "unknown"
	}
	one := func() string { return s.payloadOf(m, args, suffix) }
	switch action {
	case "findMany", "createManyAndReturn", "updateManyAndReturn":
		return "(" + one() + ")[]"
	case "findFirst", "findUnique":
		return one() + " | null"
	case "createMany", "updateMany", "deleteMany":
		return "{ count: number }"
	case "count":
		sel := args.Get("select")
		if sel == nil || len(sel.Keys) == 0 {
			return "number"
		}
		parts := []string{}
		for _, k := range sel.Keys {
			if sel.Get(k).on() {
				parts = append(parts, k+": number")
			}
		}
		return "{ " + strings.Join(parts, "; ") + " }"
	case "aggregate":
		return s.aggregates(m, args, suffix, nil)
	case "groupBy":
		var by []string
		if b := args.Get("by"); b != nil {
			for _, x := range b.List {
				by = append(by, x.Str)
			}
			if b.Str != "" {
				by = append(by, b.Str)
			}
		}
		return "(" + s.aggregates(m, args, suffix, by) + ")[]"
	}
	return one()
}

func (s *Schema) aggregates(m *Model, args *Node, suffix string, by []string) string {
	var parts []string
	for _, f := range by {
		if fd := m.fields[f]; fd != nil {
			parts = append(parts, f+": "+s.tsScalar(fd, suffix))
		}
	}
	var aggs []string
	if args != nil {
		for _, k := range args.Keys {
			switch k {
			case "_count", "_avg", "_sum", "_min", "_max":
				aggs = append(aggs, k)
			}
		}
	}
	for _, agg := range aggs {
		n := args.Get(agg)
		if !n.on() {
			continue
		}
		if n.True && n.Vals == nil {
			if agg == "_count" {
				parts = append(parts, "_count: number")
			}
			continue
		}
		var fs []string
		for _, k := range n.Keys {
			if !n.Get(k).on() {
				continue
			}
			if k == "_all" || agg == "_count" {
				fs = append(fs, k+": number")
				continue
			}
			fd := m.fields[k]
			if fd == nil {
				continue
			}
			t := "number | null"
			switch {
			case fd.Type == "Decimal":
				t = Prefix + "Decimal" + suffix + " | null"
			case agg == "_min" || agg == "_max":
				c := *fd
				c.Optional, c.List = false, false
				t = s.tsScalar(&c, suffix) + " | null"
			}
			fs = append(fs, k+": "+t)
		}
		parts = append(parts, agg+": { "+strings.Join(fs, "; ")+" }")
	}
	return "{ " + strings.Join(parts, "; ") + " }"
}

// payloadOf is the type of a record of m read with args' select, include
// and omit.
func (s *Schema) payloadOf(m *Model, args *Node, suffix string) string {
	var parts []string
	relation := func(f *Field, n *Node) string {
		t := s.models[f.Type]
		var inner string
		if n != nil && n.Vals != nil {
			inner = s.payloadOf(t, n, suffix)
		} else {
			inner = s.payloadOf(t, nil, suffix)
		}
		switch {
		case f.List:
			return "(" + inner + ")[]"
		case f.Optional:
			return inner + " | null"
		}
		return inner
	}
	count := func(n *Node) string {
		var fs []string
		if n.True && n.Vals == nil {
			for _, f := range m.Fields {
				if f.Kind == Object && f.List {
					fs = append(fs, f.Name+": number")
				}
			}
		} else {
			sel := n
			if x := n.Get("select"); x != nil {
				sel = x
			}
			for _, k := range sel.Keys {
				if sel.Get(k).on() {
					fs = append(fs, k+": number")
				}
			}
		}
		return "_count: { " + strings.Join(fs, "; ") + " }"
	}
	if sel := args.Get("select"); sel != nil && sel.Vals != nil {
		for _, k := range sel.Keys {
			v := sel.Get(k)
			if !v.on() {
				continue
			}
			if k == "_count" {
				parts = append(parts, count(v))
				continue
			}
			f := m.fields[k]
			if f == nil {
				continue
			}
			if f.Kind == Object {
				parts = append(parts, k+": "+relation(f, v))
			} else {
				parts = append(parts, k+": "+s.tsScalar(f, suffix))
			}
		}
		return "{ " + strings.Join(parts, "; ") + " }"
	}
	omit := args.Get("omit")
	if whole(m, omit, args.Get("include")) {
		// Of no select, omit or include: the model's own type, which the
		// program names (a Prisma AuditEvent) to read what it gives.
		return Prefix + m.Name + suffix
	}
	for _, f := range m.Scalars() {
		if omit.Get(f.Name).on() {
			continue
		}
		parts = append(parts, f.Name+": "+s.tsScalar(f, suffix))
	}
	if inc := args.Get("include"); inc != nil {
		for _, k := range inc.Keys {
			v := inc.Get(k)
			if !v.on() {
				continue
			}
			if k == "_count" {
				parts = append(parts, count(v))
				continue
			}
			if f := m.fields[k]; f != nil && f.Kind == Object {
				parts = append(parts, k+": "+relation(f, v))
			}
		}
	}
	return "{ " + strings.Join(parts, "; ") + " }"
}

// whole reports a query that gives each scalar of m and no relation: of
// no omit and no include of m.
func whole(m *Model, omit, include *Node) bool {
	for _, f := range m.Scalars() {
		if omit.Get(f.Name).on() {
			return false
		}
	}
	if include != nil {
		for _, k := range include.Keys {
			if include.Get(k).on() {
				return false
			}
		}
	}
	return true
}
