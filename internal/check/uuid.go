package check

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// UUID types the npm package uuid, which Go backs: v4 and v7 (random, and
// by time, ordered as they are made), v3 and v5 (of a name in a namespace),
// validate, version, NIL and MAX.
type UUID struct{}

const libUUID = "uuid.fn"

// uuidFuncs are the functions of uuid gode serves, by name.
var uuidFuncs = map[string]bool{"v3": true, "v4": true, "v5": true, "v7": true, "validate": true, "version": true}

// uuidConsts are its constants, as the Go literals they are.
var uuidConsts = map[string]string{
	"NIL": `"00000000-0000-0000-0000-000000000000"`,
	"MAX": `"ffffffff-ffff-ffff-ffff-ffffffffffff"`,
}

// UUIDNamespaces are v3.DNS, v5.URL and the other: namespaces as uuid
// names them.
var UUIDNamespaces = map[string]string{
	"DNS": "6ba7b810-9dad-11d1-80b4-00c04fd430c8",
	"URL": "6ba7b811-9dad-11d1-80b4-00c04fd430c8",
}

var uuidVersion = &FuncInfo{Name: "version", GoName: "version", Type: &Func{Result: Number, Throws: true}}

func (UUID) Bind(c *Checker, imp *syntax.Import) bool {
	if imp.Source != "uuid" {
		return false
	}
	if imp.Namespace != "" || imp.Default != "" {
		c.errorf(imp.Pos, "GODE_BIND_003", "gode supports uuid through its names, as import { v7 } from \"uuid\"")
	}
	for i, name := range imp.Names {
		local := name
		if i < len(imp.Locals) {
			local = imp.Locals[i]
		}
		if lit, ok := uuidConsts[name]; ok {
			c.Declare(&Symbol{Name: local, GoName: lit, Kind: SymModuleVar, Type: String, Const: true})
			continue
		}
		if !uuidFuncs[name] {
			c.errorf(imp.Pos, "GODE_BIND_003", "uuid's %q is not supported; gode supports v3, v4, v5, v7, validate, version, NIL and MAX", name)
			continue
		}
		c.Declare(&Symbol{Name: local, GoName: "godeUUID", Kind: SymLib, Type: &Type{Kind: KLib, Lib: libUUID + "." + name}, Const: true})
	}
	return true
}

func (UUID) TypeNamed(name string) (*Type, bool) { return nil, false }

// Member is v5.DNS and v5.URL (v3's too): the namespace's UUID.
func (UUID) Member(c *Checker, e *syntax.MemberExpr, recv *Type) (*Type, bool) {
	if recv.Kind != KLib || (recv.Lib != libUUID+".v3" && recv.Lib != libUUID+".v5") {
		return nil, false
	}
	if _, ok := UUIDNamespaces[e.Name]; !ok {
		c.errorf(e.Pos, "GODE_TYPE_002", "uuid's %s has DNS and URL", e.Name)
		return Invalid, true
	}
	c.Info.Members[e] = &MemberInfo{Lib: "uuid.namespace"}
	return String, true
}

func (UUID) TopLevel(c *Checker, stmt syntax.Stmt) bool { return false }

func (UUID) Finish(c *Checker) {}

func (UUID) Call(c *Checker, e *syntax.CallExpr, recv *Type, method string) (*Type, bool) {
	if method != "" || recv.Kind != KLib || len(recv.Lib) <= len(libUUID) || recv.Lib[:len(libUUID)] != libUUID {
		return nil, false
	}
	name := recv.Lib[len(libUUID)+1:]
	c.Info.Calls[e] = &CallInfo{Kind: CallLib, Builtin: "uuid." + name}
	want := map[string][]*Type{
		"v4": nil, "v7": nil,
		"v3": {String, String}, "v5": {String, String},
		"validate": {Unknown}, "version": {String},
	}[name]
	if len(e.Args) != len(want) {
		if len(want) == 0 {
			c.errorf(e.Pos, "GODE_TYPE_002", "uuid's %s takes no arguments in gode: options and buffers are not supported", name)
		} else {
			c.errorf(e.Pos, "GODE_TYPE_002", "uuid's %s takes %d arguments", name, len(want))
		}
		c.args(e.Args)
	} else {
		for i, arg := range e.Args {
			c.want(arg, c.expr(arg, want[i]), want[i])
		}
	}
	switch name {
	case "validate":
		return Bool, true
	case "version":
		c.noteCall(e.Pos, uuidVersion)
		return Number, true
	}
	return String, true
}
