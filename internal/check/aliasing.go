package check

import (
	"fmt"
	"slices"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// A JavaScript array is shared by every name that holds it; a Go slice
// is not: push and pop on one copy of a slice change only that copy's
// length. checkAliases rejects, in a function body, push and pop on a
// local array that another name may hold: one read from a property,
// element, Map entry or other variable, or one stored somewhere, or
// passed to a function, before the call.

// MapEntry returns m.get(k), maybe with !, that x is: push and pop on it
// write the Map entry back.
func MapEntry(x syntax.Expr, info *Info) (*syntax.CallExpr, bool) {
	if a, ok := x.(*syntax.AssertExpr); ok && a.Op == "!" {
		x = a.X
	}
	call, ok := x.(*syntax.CallExpr)
	if !ok {
		return nil, false
	}
	ci := info.Calls[call]
	return call, ci != nil && ci.Builtin == "map.get"
}

// arrayPlace reports whether push and pop can change x where it is
// kept: a variable, a property, an element or a Map entry.
func (c *Checker) arrayPlace(x syntax.Expr) bool {
	switch x := x.(type) {
	case *syntax.Ident:
		return true
	case *syntax.MemberExpr:
		info := c.Info.Members[x]
		return !x.Optional && info != nil && (info.Field != nil || info.Builtin == "record.key") && c.arrayPlace(x.X)
	case *syntax.IndexExpr:
		return c.arrayPlace(x.X)
	case *syntax.AssertExpr:
		if _, ok := MapEntry(x, c.Info); ok {
			return true
		}
		return x.Op == "!" && c.arrayPlace(x.X)
	case *syntax.CallExpr:
		_, ok := MapEntry(x, c.Info)
		return ok
	}
	return false
}

type aliasEvent struct {
	pos  syntax.Pos
	node any
	// exits are the blocks ending in return or throw the event is in:
	// what happens there is over for code after them.
	exits []*syntax.Block
}

// exitsBlock reports a block that ends in return or throw.
func exitsBlock(b *syntax.Block) bool {
	if len(b.Stmts) == 0 {
		return false
	}
	switch b.Stmts[len(b.Stmts)-1].(type) {
	case *syntax.ReturnStmt, *syntax.ThrowStmt:
		return true
	}
	return false
}

func before(a, b syntax.Pos) bool {
	return a.Line < b.Line || a.Line == b.Line && a.Col < b.Col
}

// checkAliases runs on a function body once it is checked.
func (c *Checker) checkAliases(body *syntax.Block) {
	if body == nil {
		return
	}
	shared := map[*Symbol]string{}          // why the array may be held elsewhere
	escapes := map[*Symbol][]aliasEvent{}   // where it is stored or passed
	mutations := map[*Symbol][]aliasEvent{} // push and pop on it
	mutationCalls := map[*Symbol][]*syntax.CallExpr{}
	// fromEntry is the Map entry, m.get(k), a local was read from, and
	// setBack where m.set(k, local) stores it again.
	fromEntry := map[*Symbol]string{}
	setBack := map[*Symbol][]aliasEvent{}
	// fromGet is the m.get(k) a const was set to, when m and k do not
	// change, and statements the calls that are statements of their own.
	fromGet := map[*Symbol]*syntax.CallExpr{}
	statements := map[*syntax.CallExpr]bool{}
	// declLoops are the loops a local is declared in: each of their
	// iterations has an array of its own.
	declLoops := map[*Symbol][]any{}
	var loops []any
	local := func(e syntax.Expr) *Symbol {
		for {
			a, ok := e.(*syntax.AssertExpr)
			if !ok {
				break
			}
			e = a.X
		}
		id, ok := e.(*syntax.Ident)
		if !ok {
			return nil
		}
		sym := c.Info.Uses[id]
		if sym != nil && sym.NarrowedFrom != nil {
			sym = sym.NarrowedFrom
		}
		if sym == nil || sym.Kind != SymLocal || NonNull(sym.Type).Kind != KArray {
			return nil
		}
		return sym
	}
	// stored reports why the array e evaluates to may be held by another
	// name, "" when it is a new one.
	var stored func(e syntax.Expr) string
	stored = func(e syntax.Expr) string {
		switch e := e.(type) {
		case *syntax.Ident:
			if sym := c.Info.Uses[e]; sym != nil && NonNull(sym.Type).Kind == KArray {
				return "it is the array " + e.Name + " holds"
			}
		case *syntax.MemberExpr:
			if t := c.Info.Types[e]; t != nil && NonNull(t).Kind == KArray {
				return "it is the array a property holds"
			}
		case *syntax.IndexExpr:
			return "it is the array an element holds"
		case *syntax.CallExpr:
			if ci := c.Info.Calls[e]; ci != nil && (ci.Builtin == "map.get" || ci.Builtin == "array.find" || ci.Builtin == "array.at" || ci.Builtin == "array.pop" || ci.Builtin == "array.findLast") {
				return "it is an array the collection holds"
			}
		case *syntax.AssertExpr:
			return stored(e.X)
		case *syntax.CondExpr:
			if s := stored(e.Then); s != "" {
				return s
			}
			return stored(e.Else)
		case *syntax.BinaryExpr:
			if e.Op == "??" || e.Op == "||" {
				if s := stored(e.X); s != "" {
					return s
				}
				return stored(e.Y)
			}
		}
		return ""
	}
	var exits []*syntax.Block
	escape := func(e syntax.Expr, pos syntax.Pos) {
		if sym := local(e); sym != nil {
			escapes[sym] = append(escapes[sym], aliasEvent{pos, loopsCopy(loops), slices.Clone(exits)})
		}
	}
	var visit func(n any) bool
	visit = func(n any) bool {
		switch n := n.(type) {
		case *syntax.Block:
			if exitsBlock(n) {
				exits = append(exits, n)
				walkChildren(n, visit)
				exits = exits[:len(exits)-1]
				return false
			}
		case *syntax.ArrowFunc:
			// Runs later, maybe: its pushes count where it is written.
		case *syntax.ForStmt, *syntax.ForOfStmt, *syntax.WhileStmt:
			loops = append(loops, n)
			if fo, ok := n.(*syntax.ForOfStmt); ok {
				for _, sym := range c.Info.Defs[fo] {
					declLoops[sym] = loopsCopy(loops)
				}
			}
			walkChildren(n, visit)
			loops = loops[:len(loops)-1]
			if fo, ok := n.(*syntax.ForOfStmt); ok && !fo.In {
				// for (const row of grid): row is grid's element.
				for _, sym := range c.Info.Defs[fo] {
					if sym != nil && NonNull(sym.Type).Kind == KArray {
						shared[sym] = "it is an element of the array it loops over"
					}
				}
			}
			return false
		case *syntax.VarStmt:
			for _, sym := range c.Info.Defs[n] {
				declLoops[sym] = loopsCopy(loops)
			}
			if n.Value != nil {
				escape(n.Value, n.Pos)
				for _, sym := range c.Info.Defs[n] {
					if why := stored(n.Value); why != "" && len(n.Names) == 0 {
						shared[sym] = why
						fromEntry[sym] = c.entryKey(n.Value)
						if get, ok := MapEntry(n.Value, c.Info); ok && sym.Const && c.stablePath(get.Fn.(*syntax.MemberExpr).X) && c.stablePath(get.Args[0]) {
							fromGet[sym] = get
						}
					}
				}
			}
		case *syntax.ExprStmt:
			if call, ok := n.X.(*syntax.CallExpr); ok {
				statements[call] = true
			}
		case *syntax.AssignStmt:
			if sym := local(n.Value); sym != nil && n.Op == "=" {
				// rec[k] = list: list stored again where it was read.
				if k := c.entryKey(n.Target); k != "" {
					setBack[sym] = append(setBack[sym], aliasEvent{pos: n.Pos, node: k})
				}
			}
			if n.Op == "=" {
				escape(n.Value, n.Pos)
				if sym := local(n.Target); sym != nil {
					if why := stored(n.Value); why != "" {
						shared[sym] = why
					}
				}
			}
		case *syntax.ObjectLit:
			for _, p := range n.Props {
				if !p.Spread {
					escape(p.Value, p.Value.ExprPos())
				}
			}
		case *syntax.ArrayLit:
			for _, el := range n.Elems {
				if _, spread := el.(*syntax.SpreadExpr); !spread {
					escape(el, el.ExprPos())
				}
			}
		case *syntax.NewExpr:
			for _, a := range n.Args {
				escape(a, a.ExprPos())
			}
		case *syntax.CallExpr:
			ci := c.Info.Calls[n]
			if ci != nil && lengthChanging[ci.Builtin] {
				if m, ok := n.Fn.(*syntax.MemberExpr); ok {
					if sym := local(m.X); sym != nil {
						mutations[sym] = append(mutations[sym], aliasEvent{n.Pos, loopsCopy(loops), slices.Clone(exits)})
						mutationCalls[sym] = append(mutationCalls[sym], n)
					}
				}
			}
			if ci != nil && ci.Builtin == "map.set" && len(n.Args) == 2 {
				if sym := local(n.Args[1]); sym != nil {
					if k := c.entryKey(n); k != "" {
						setBack[sym] = append(setBack[sym], aliasEvent{pos: n.Pos, node: k})
					}
				}
			}
			retains := ci == nil || ci.Kind != CallBuiltin
			switch {
			case ci == nil:
			case ci.Builtin == "array.push", ci.Builtin == "array.unshift", ci.Builtin == "array.splice", ci.Builtin == "map.set", ci.Builtin == "set.add":
				retains = true
			}
			if retains {
				for _, a := range n.Args {
					escape(a, a.ExprPos())
				}
			}
		}
		return true
	}
	walkChildren(body, visit)
	for sym, ms := range mutations {
		writeBack := fromGet[sym] != nil
		for i := range ms {
			if !statements[mutationCalls[sym][i]] {
				writeBack = false
			}
		}
		for _, m := range ms {
			why := shared[sym]
			if writeBack {
				why = "" // written back below
			}
			if why != "" && fromEntry[sym] != "" {
				// m.get(k) ?? [], pushed to, then m.set(k, it): the entry
				// is the array again.
				for _, s := range setBack[sym] {
					if s.node.(string) == fromEntry[sym] && before(m.pos, s.pos) {
						why = ""
						break
					}
				}
				if why == "" {
					continue
				}
			}
			if why == "" {
				for _, e := range escapes[sym] {
					if len(e.exits) > 0 && !slices.Contains(m.exits, e.exits[len(e.exits)-1]) {
						continue // stored on a way out the push is not on
					}
					if before(e.pos, m.pos) || shareLoop(e.node.([]any), m.node.([]any), declLoops[sym]) {
						why = "it was stored or passed before, and is the same array there"
						break
					}
				}
			}
			if why != "" {
				c.errorf(m.pos, "GODE_SUBSET_001", "push, pop, shift, unshift and splice on %s would not change the array other names hold (%s): Go arrays are values; change it where it is kept, or copy it with [...%s]", sym.Name, why, sym.Name)
				writeBack = false
				break
			}
		}
		if writeBack {
			// const list = m.get(k); ...; list.push(x): m.set(k, list)
			// after each change.
			get := fromGet[sym]
			fn := get.Fn.(*syntax.MemberExpr)
			for _, call := range mutationCalls[sym] {
				recv := call.Fn.(*syntax.MemberExpr).X
				set := &syntax.CallExpr{Pos: call.Pos, Fn: &syntax.MemberExpr{Pos: fn.Pos, X: fn.X, Name: "set"}, Args: []syntax.Expr{get.Args[0], recv}}
				c.Info.Calls[set] = &CallInfo{Kind: CallBuiltin, Builtin: "map.set", Recv: c.Info.Calls[get].Recv}
				c.Info.Types[set] = c.Info.Types[fn.X]
				c.Info.WriteBacks[call] = set
			}
		}
	}
}

// stablePath reports whether e names the same thing all through a
// function: a literal, a const, or a property of one, as this.groups (which the function is not expected to replace).
func (c *Checker) stablePath(e syntax.Expr) bool {
	switch e := e.(type) {
	case *syntax.StringLit, *syntax.NumberLit:
		return true
	case *syntax.Ident:
		sym := c.Info.Uses[e]
		if sym != nil && sym.NarrowedFrom != nil {
			sym = sym.NarrowedFrom
		}
		return sym != nil && (sym.Const || e.Name == "this")
	case *syntax.MemberExpr:
		info := c.Info.Members[e]
		return !e.Optional && info != nil && info.Field != nil && c.stablePath(e.X)
	}
	return false
}

// entryKey names the Map entry of m.get(k) or m.set(k, v), maybe within
// m.get(k) ?? [], when m and k are names, properties or literals: "" for
// anything else.
func (c *Checker) entryKey(e syntax.Expr) string {
	switch x := e.(type) {
	case *syntax.BinaryExpr:
		if x.Op == "??" || x.Op == "||" {
			return c.entryKey(x.X)
		}
		return ""
	case *syntax.AssertExpr:
		return c.entryKey(x.X)
	case *syntax.IndexExpr:
		// rec[k] of a Record, as m.get(k) of a Map.
		if t := c.Info.Types[x.X]; t == nil || NonNull(t).Kind != KRecord || x.Optional {
			return ""
		}
		recv, key := PathKey(x.X), PathKey(x.Index)
		if s, ok := x.Index.(*syntax.StringLit); ok {
			key = "\"" + s.Value
		}
		if recv == "" || key == "" {
			return ""
		}
		return recv + "\x00" + key
	}
	call, ok := e.(*syntax.CallExpr)
	if !ok || len(call.Args) == 0 {
		return ""
	}
	ci := c.Info.Calls[call]
	m, ok := call.Fn.(*syntax.MemberExpr)
	if ci == nil || !ok || ci.Builtin != "map.get" && ci.Builtin != "map.set" {
		return ""
	}
	recv, key := PathKey(m.X), PathKey(call.Args[0])
	switch k := call.Args[0].(type) {
	case *syntax.StringLit:
		key = "\"" + k.Value
	case *syntax.NumberLit:
		key = fmt.Sprint(k.Value)
	}
	if recv == "" || key == "" {
		return ""
	}
	return recv + "\x00" + key
}

// lengthChanging are the array methods that change its length.
var lengthChanging = map[string]bool{"array.push": true, "array.pop": true, "array.shift": true, "array.unshift": true, "array.splice": true}

func loopsCopy(loops []any) []any {
	return append([]any(nil), loops...)
}

// shareLoop reports whether a and b are in a loop that runs them both
// on the same array: one the array's declaration is not in.
func shareLoop(a, b, decl []any) bool {
	for _, x := range a {
		if slices.Contains(decl, x) {
			continue
		}
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}
	return false
}

// walkChildren walks what is under n, not n itself.
func walkChildren(n any, fn func(any) bool) {
	first := true
	syntax.Walk(n, func(x any) bool {
		if first {
			first = false
			return true
		}
		return fn(x)
	})
}
