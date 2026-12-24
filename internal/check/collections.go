package check

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// Map and Set keep their entries in insertion order, as in JavaScript.
// Keys compare as JavaScript compares them: strings, numbers and booleans
// by value (NaN equal to NaN, -0 to 0), objects and Dates by identity.

// keyOK reports whether Go can compare t as a Map key or Set element does.
func keyOK(t *Type) bool {
	switch t.Kind {
	case KString, KNumber, KBool, KDate, KHandle, KInvalid, KSymbol, KCtor, KClassRef:
		return true
	case KStruct:
		return !t.Struct.External
	case KOneOf:
		// string | symbol | a class type: each by value or identity.
		if !IsMixedUnion(t) && !IsObjectUnion(t) {
			return false
		}
		for _, m := range t.Members {
			if !keyOK(m) {
				return false
			}
		}
		return true
	}
	return false
}

func (c *Checker) mapType(pos syntax.Pos, key, elem *Type) *Type {
	if !keyOK(key) {
		c.errorf(pos, "GODE_TYPE_001", "Map keys must be strings, numbers, booleans, objects or Dates, got %s", key)
		return Invalid
	}
	return MapOf(key, elem)
}

func (c *Checker) setType(pos syntax.Pos, elem *Type) *Type {
	if !keyOK(elem) {
		c.errorf(pos, "GODE_TYPE_001", "Set elements must be strings, numbers, booleans, objects or Dates, got %s", elem)
		return Invalid
	}
	return SetOf(elem)
}

// weakSetType is WeakSet<T>, of objects.
func (c *Checker) weakSetType(pos syntax.Pos, elem *Type) *Type {
	switch NonNull(elem).Kind {
	case KUnknown, KStruct, KArray, KRecord, KMap, KSet, KDate, KError, KFunc, KTuple:
		return &Type{Kind: KSet, Elem: elem, Weak: true}
	case KInvalid:
		return Invalid
	}
	c.errorf(pos, "GODE_TYPE_001", "WeakSet elements are objects, not %s", elem)
	return Invalid
}

// newWeakSet checks new WeakSet<T>().
func (c *Checker) newWeakSet(e *syntax.NewExpr, expected *Type) *Type {
	var t *Type
	switch {
	case len(e.TypeArgs) == 1:
		t = c.weakSetType(e.Pos, c.resolveType(e.TypeArgs[0]))
	case len(e.TypeArgs) == 0 && expected != nil && NonNull(expected).Kind == KSet && NonNull(expected).Weak:
		t = NonNull(expected)
	default:
		c.errorf(e.Pos, "GODE_TYPE_001", "new WeakSet needs its element type, as new WeakSet<object>()")
		c.args(e.Args)
		return Invalid
	}
	if len(e.Args) > 0 {
		c.errorf(e.Pos, "GODE_SUBSET_001", "new WeakSet takes no values; add them")
		c.args(e.Args)
	}
	return t
}

// newCollection checks new Map(), new Map(entries), new Set() and
// new Set(values). The types come from type arguments, the expected type or
// the values given.
func (c *Checker) newCollection(e *syntax.NewExpr, expected *Type) *Type {
	isMap := e.Name == "Map"
	var t *Type
	switch {
	case isMap && len(e.TypeArgs) == 2:
		t = c.mapType(e.Pos, c.resolveType(e.TypeArgs[0]), c.resolveType(e.TypeArgs[1]))
	case !isMap && len(e.TypeArgs) == 1:
		t = c.setType(e.Pos, c.resolveType(e.TypeArgs[0]))
	case len(e.TypeArgs) > 0:
		c.errorf(e.Pos, "GODE_TYPE_002", "%s takes %d type argument(s)", e.Name, map[bool]int{true: 2, false: 1}[isMap])
		c.args(e.Args)
		return Invalid
	case expected != nil && NonNull(expected).Kind == KMap && isMap,
		expected != nil && NonNull(expected).Kind == KSet && !isMap:
		t = NonNull(expected)
	}
	if t != nil && t.Kind == KInvalid {
		c.args(e.Args)
		return Invalid
	}
	if len(e.Args) > 1 {
		c.errorf(e.Pos, "GODE_TYPE_002", "new %s takes at most one argument", e.Name)
		c.args(e.Args[1:])
	}
	if len(e.Args) == 0 {
		if t == nil {
			hint := "new Set<string>()"
			if isMap {
				hint = "new Map<string, number>()"
			}
			c.errorf(e.Pos, "GODE_TYPE_001", "cannot infer the types of new %s(); write them, as in %s, or annotate the variable", e.Name, hint)
			return Invalid
		}
		return t
	}
	arg := e.Args[0]
	if t != nil {
		// The entries, or values, of the known types.
		want := ArrayOf(t.Elem)
		if isMap {
			want = ArrayOf(TupleOf(t.Key, t.Elem))
		}
		c.want(arg, c.expr(arg, want), want)
		return t
	}
	if isMap {
		// new Map([["a", 1]]): the types of the first pair.
		if lit, ok := arg.(*syntax.ArrayLit); ok && len(lit.Elems) > 0 {
			if pair, ok := lit.Elems[0].(*syntax.ArrayLit); ok && len(pair.Elems) == 2 && isPlainValue(pair.Elems[0]) && isPlainValue(pair.Elems[1]) {
				key, elem := c.expr(pair.Elems[0], nil), c.expr(pair.Elems[1], nil)
				if key.Kind == KInvalid || elem.Kind == KInvalid {
					return Invalid
				}
				t = c.mapType(e.Pos, key, elem)
				if t.Kind != KInvalid {
					want := ArrayOf(TupleOf(key, elem))
					c.want(arg, c.expr(arg, want), want)
				}
				return t
			}
		}
		got := c.expr(arg, ArrayOf(pairHint))
		if got.Kind == KArray && got.Elem.Kind == KTuple && len(got.Elem.Members) == 2 {
			return c.mapType(e.Pos, got.Elem.Members[0], got.Elem.Members[1])
		}
		if got.Kind == KMap {
			return got
		}
		if got.Kind != KInvalid {
			c.errorf(arg.ExprPos(), "GODE_TYPE_002", "new Map takes an array of [key, value] pairs, got %s", got)
		}
		return Invalid
	}
	got := c.expr(arg, nil)
	switch got.Kind {
	case KArray:
		return c.setType(e.Pos, got.Elem)
	case KSet:
		return got
	case KInvalid:
		return Invalid
	}
	c.errorf(arg.ExprPos(), "GODE_TYPE_002", "new Set takes an array, got %s", got)
	return Invalid
}

// isPlainValue reports whether checking e twice is harmless: a literal or
// a name.
func isPlainValue(e syntax.Expr) bool {
	switch e.(type) {
	case *syntax.StringLit, *syntax.NumberLit, *syntax.BoolLit, *syntax.Ident:
		return true
	}
	return false
}

// collectionCall checks the methods of a Map or a Set.
func (c *Checker) collectionCall(e *syntax.CallExpr, recv *Type, method string) *Type {
	kind := "set."
	key := recv.Elem
	if recv.Kind == KMap {
		kind = "map."
		key = recv.Key
	}
	c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: kind + method, Recv: recv}
	sig := func(result *Type, params ...*Type) *Type {
		return c.fixedArgs(e, method, methodSig{params, len(params), result})
	}
	if recv.Weak && method != "has" && method != "delete" && method != "add" {
		c.errorf(e.Pos, "GODE_SUBSET_001", "a WeakSet has add, has and delete, not %s", method)
		c.args(e.Args)
		return Invalid
	}
	switch method {
	case "has", "delete":
		return sig(Bool, key)
	case "clear":
		return sig(Void)
	case "keys":
		return sig(IterOf(key))
	case "values":
		return sig(IterOf(recv.Elem))
	case "entries":
		return sig(IterOf(TupleOf(key, recv.Elem)))
	case "forEach":
		params := []*Type{recv.Elem, key}
		if recv.Kind == KSet {
			params = []*Type{recv.Elem}
		}
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "forEach needs a callback")
			c.args(e.Args)
			return Void
		}
		if id, ok := e.Args[0].(*syntax.Ident); ok {
			if sym := c.lookupDeclaring(id.Name); sym != nil && sym.Kind == SymFunc && sym.Func != nil {
				e.Args[0] = &syntax.ArrowFunc{Pos: id.Pos, Ref: id}
			}
		}
		arrow, ok := e.Args[0].(*syntax.ArrowFunc)
		if !ok {
			c.errorf(e.Args[0].ExprPos(), "GODE_SUBSET_001", "forEach needs an inline arrow function")
			c.expr(e.Args[0], nil)
			return Void
		}
		c.Info.Types[arrow] = c.inlineArrow(arrow, &Type{Kind: KFunc, Func: &Func{Params: params}})
		return Void
	}
	if recv.Kind == KMap {
		switch method {
		case "get":
			return UndefOf(sig(recv.Elem, key))
		case "set":
			return sig(recv, key, recv.Elem)
		}
	} else if method == "add" {
		return sig(recv, key)
	} else {
		switch method {
		case "union", "intersection", "difference", "symmetricDifference":
			return sig(recv, recv)
		case "isSubsetOf", "isSupersetOf", "isDisjointFrom":
			return sig(Bool, recv)
		}
	}
	c.errorf(e.Fn.ExprPos(), "GODE_SUBSET_001", "%s method %s() is not supported", map[bool]string{true: "Map", false: "Set"}[recv.Kind == KMap], method)
	c.args(e.Args)
	return Invalid
}
