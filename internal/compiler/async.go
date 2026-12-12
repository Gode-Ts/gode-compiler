package compiler

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// implicitAsync makes async the components that render an async component
// or a <Suspense> boundary, as React lets a component do: <Wrap> renders
// <Slow>, an async function of its props, so Wrap waits for it. Their
// elements are awaited where they are used, as those of async components.
// A child {xs.map((x) => <Item x={x} />)} whose callback renders an async
// component is {await Promise.all(xs.map(async (x) => ...))}: the items
// render at once, and the component waits for them.
func implicitAsync(files []*syntax.File) {
	async := map[string]bool{"Suspense": true}
	type comp struct {
		name  string
		fd    *syntax.FuncDecl
		arrow *syntax.ArrowFunc
	}
	// Every function, which may map to async components; components may
	// become async.
	var funcs []comp
	for _, f := range files {
		for _, fd := range f.Funcs {
			if fd.Body == nil {
				// A client component's declaration.
				if fd.Async {
					async[fd.Name] = true
				}
				continue
			}
			funcs = append(funcs, comp{name: fd.Name, fd: fd})
			if fd.Async {
				async[fd.Name] = true
			}
		}
		for _, st := range f.Stmts {
			v, ok := st.(*syntax.VarStmt)
			if !ok || v.Name == "" {
				continue
			}
			if a, ok := v.Value.(*syntax.ArrowFunc); ok {
				funcs = append(funcs, comp{name: v.Name, arrow: a})
				if a.Async {
					async[v.Name] = true
				}
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for _, c := range funcs {
			var body any = c.fd
			if c.arrow != nil {
				body = c.arrow
			}
			if asyncMaps(body, async) {
				changed = true
			}
			if async[c.name] || !syntax.IsComponent(c.name) || !rendersAsync(body, async) {
				continue
			}
			async[c.name] = true
			changed = true
			if c.fd != nil {
				c.fd.Async = true
				c.fd.Result = promiseOf(c.fd.Result)
			} else {
				c.arrow.Async = true
				c.arrow.Result = promiseOf(c.arrow.Result)
			}
		}
	}
}

// rendersAsync reports whether the function n has, outside nested
// functions, an element of a component in async.
func rendersAsync(n any, async map[string]bool) bool {
	found := false
	// An arrow component's own arrow is the first walked.
	_, top := n.(*syntax.ArrowFunc)
	syntax.Walk(n, func(x any) bool {
		if found {
			return false
		}
		switch x := x.(type) {
		case *syntax.ArrowFunc:
			if !top {
				return false
			}
			top = false
		case *syntax.JSXElement:
			if async[x.Tag] {
				found = true
				return false
			}
		case *syntax.AwaitExpr:
			found = true // a .map asyncMaps made await
			return false
		}
		return true
	})
	return found
}

// asyncMaps rewrites the children of n's elements that map an array with
// a callback rendering an async component, and reports whether it did.
func asyncMaps(n any, async map[string]bool) bool {
	did := false
	syntax.Walk(n, func(x any) bool {
		el, ok := x.(*syntax.JSXElement)
		if !ok {
			return true
		}
		for i, child := range el.Children {
			call, ok := child.(*syntax.CallExpr)
			if !ok || len(call.Args) == 0 {
				continue
			}
			m, ok := call.Fn.(*syntax.MemberExpr)
			if !ok || m.Name != "map" {
				continue
			}
			cb, ok := call.Args[0].(*syntax.ArrowFunc)
			if !ok || cb.Async || !rendersAsync(cb, async) {
				continue
			}
			cb.Async = true
			all := &syntax.CallExpr{Pos: call.Pos, Fn: &syntax.MemberExpr{Pos: call.Pos, X: &syntax.Ident{Pos: call.Pos, Name: "Promise"}, Name: "all"}, Args: []syntax.Expr{call}}
			el.Children[i] = &syntax.AwaitExpr{Pos: call.Pos, X: all}
			did = true
		}
		return true
	})
	return did
}

// promiseOf is Promise<t> for an async function's result, nil when it has
// none written.
func promiseOf(t *syntax.TypeExpr) *syntax.TypeExpr {
	if t == nil || t.Kind == syntax.TypeName && t.Name == "Promise" {
		return t
	}
	return &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeName, Name: "Promise", Args: []*syntax.TypeExpr{t}}
}
