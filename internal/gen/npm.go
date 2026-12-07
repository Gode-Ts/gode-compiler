package gen

import (
	"fmt"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
)

// NPMBundle is the file, next to the generated Go, that holds the npm
// packages the program imports, bundled into one script by godec.
const NPMBundle = "gode_npm_bundle.js"

// NPMGlobal is the global the bundle assigns its module namespaces to, as
// m0, m1, ... in the order of Info.NPMModules.
const NPMGlobal = "__gode"

// npmFunc writes the Go wrapper of a function exported by an npm package.
// It converts the arguments to JavaScript values by type, calls the
// function in the JavaScript runtime and converts the result back.
func (g *gen) npmFunc(fi *check.FuncInfo) {
	g.helper("godeJS")
	g.use("github.com/dop251/goja")
	module := 0
	for i, m := range g.info.NPMModules {
		if m == fi.NPM.Module {
			module = i
		}
	}
	what := npmDescribe(fi.NPM)
	result := fi.Type.Result
	fail := "return err"
	if result.Kind != check.KVoid {
		fail = "return " + g.zero(result) + ", err"
	}
	g.line("// %s calls %s from the npm package %q.", fi.GoName, what, fi.NPM.Module)
	g.line("%s {", g.signature(fi, fi.GoName))
	g.line("godeJS.Lock()")
	g.line("defer godeJS.Unlock()")
	ref := fi.NPM
	params := fi.Params
	if ref.Class != nil && !ref.New {
		params = params[1:] // this
	}
	if ref.Getter {
		g.line("r, err := godeJSGet(this, %q)", ref.Member)
		g.line("if err != nil {\n%s\n}", fail)
		g.npmResult("r", result, what)
		g.line("}")
		return
	}
	args := make([]string, len(params))
	argsCode := func() {
		for i, p := range params {
			args[i] = fmt.Sprintf("a%d", i)
			g.npmArg(args[i], p.GoName, p.Type, fail)
		}
	}
	var call string
	switch {
	case ref.New:
		// Arguments are encoded in the runtime, so it starts first.
		g.line("err := godeJSStart()")
		g.line("if err != nil {\n%s\n}", fail)
		argsCode()
		path := []string{}
		if ref.Class.Export != "" {
			path = append(path, fmt.Sprintf("%q", ref.Class.Export))
		}
		call = fmt.Sprintf("godeJSNew(%q, \"m%d\", []string{%s}%s)", what, module, strings.Join(path, ", "), strings.Join(append([]string{""}, args...), ", "))
	case ref.Class != nil:
		g.line("f, err := godeJSMethod(this, %q, %q)", ref.Member, what)
		g.line("if err != nil {\n%s\n}", fail)
		argsCode()
		call = "godeJSCall(f" + strings.Join(append([]string{""}, args...), ", ") + ")"
	default:
		path := make([]string, len(ref.Path))
		for i, p := range ref.Path {
			path[i] = fmt.Sprintf("%q", p)
		}
		g.line("f, err := godeJSLookup(%q, \"m%d\", %s)", what, module, strings.Join(path, ", "))
		g.line("if err != nil {\n%s\n}", fail)
		argsCode()
		call = "godeJSCall(f" + strings.Join(append([]string{""}, args...), ", ") + ")"
	}
	if result.Kind == check.KVoid {
		g.line("_, err = %s", call)
		g.line("return err")
		g.line("}")
		return
	}
	g.line("r, err := %s", call)
	g.line("if err != nil {\n%s\n}", fail)
	g.npmResult("r", result, what)
	g.line("}")
}

// npmDescribe names an npm function in messages: slugify(), marked.parse().
func npmDescribe(ref *check.NPMRef) string {
	switch {
	case ref.New:
		return "new " + ref.Class.Name + "()"
	case ref.Getter:
		return ref.Class.Name + "." + ref.Member
	case ref.Class != nil:
		return ref.Class.Name + "." + ref.Member + "()"
	}
	parts := []string{ref.Module}
	for _, p := range ref.Path {
		if p != "default" {
			parts = append(parts, p)
		}
	}
	if len(ref.Path) > 0 && ref.Path[0] != "default" {
		parts = parts[1:]
	}
	return strings.Join(parts, ".") + "()"
}

// npmArg writes `name := <JavaScript value of x>`.
func (g *gen) npmArg(name, x string, t *check.Type, fail string) {
	if check.NonNull(t).Kind == check.KHandle {
		g.line("%s := godeJSArg(%s)", name, x)
		return
	}
	switch t.Kind {
	case check.KNumber, check.KString, check.KBool:
		g.line("%s := godeJS.vm.ToValue(%s)", name, x)
		return
	case check.KNullable:
		g.line("var %s goja.Value = goja.Undefined()", name)
		g.line("if %s != nil {", x)
		if t.Elem.IsReference() {
			g.line("%s, err = godeJSEncode(%s(nil, %s))", name, g.jsonEncoder(t.Elem), x)
			g.line("if err != nil {\n%s\n}", fail)
		} else {
			g.line("%s = godeJS.vm.ToValue(*%s)", name, x)
		}
		g.line("}")
		return
	}
	if enc := g.jsonEncoder(t); enc != "" {
		g.line("%s, err := godeJSEncode(%s(nil, %s))", name, enc, x)
	} else {
		// unknown values have no static shape.
		g.helper("godeJSON")
		g.line("%s, err := godeJSEncode([]byte(godeJSON(%s)))", name, x)
	}
	g.line("if err != nil {\n%s\n}", fail)
}

// npmResult writes the return of the Go value of r, of type t.
func (g *gen) npmResult(r string, t *check.Type, what string) {
	if t.Kind == check.KNullable && t.Elem.Kind == check.KHandle {
		g.line("if goja.IsUndefined(%s) || goja.IsNull(%s) {\nreturn nil, nil\n}", r, r)
		t = t.Elem
	}
	switch t.Kind {
	case check.KHandle:
		g.line("return godeJSHandle(%s, %q)", r, what)
	case check.KNumber:
		g.line("return godeJSNumber(%s, %q)", r, what)
	case check.KString:
		g.line("return godeJSString(%s, %q)", r, what)
	case check.KBool:
		g.line("return godeJSBool(%s, %q)", r, what)
	case check.KUnknown:
		g.line("var v %s", g.goType(t))
		g.line("err = godeJSDecode(%s, &v, %q, true)", r, what)
		g.line("return v, err")
	case check.KNullable:
		if !t.Elem.IsReference() {
			g.line("if goja.IsUndefined(%s) || goja.IsNull(%s) {\nreturn nil, nil\n}", r, r)
			g.line("v, err := godeJS%s(%s, %q)", map[check.Kind]string{check.KNumber: "Number", check.KString: "String", check.KBool: "Bool"}[t.Elem.Kind], r, what)
			g.line("return &v, err")
			return
		}
		g.line("var v %s", g.goType(t))
		g.line("err = godeJSDecode(%s, &v, %q, true)", r, what)
		g.line("return v, err")
	default:
		g.line("var v %s", g.goType(t))
		g.line("err = godeJSDecode(%s, &v, %q, false)", r, what)
		g.line("return v, err")
	}
}
