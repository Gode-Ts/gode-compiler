package check

// AdaptsTo reports whether an instance of a class, src, passes as dst, an
// object type of the program that no class implements, by its shape, as
// TypeScript lets it: a port of properties holding functions, each a
// method of the class taking what the port passes (an object of the
// port's own type read as the method's), or of properties, each the
// class's, passing as the port's in turn. OutboxTransactionClient, of
// the one Prisma delegate a function upserts with, is one such of a
// transaction client. Go makes the port's value of the instance.
func AdaptsTo(src, dst *Type) bool {
	return adaptsTo(src, dst, 0)
}

func adaptsTo(src, dst *Type, depth int) bool {
	ci := classOf(src)
	if depth > 4 || ci == nil || src.Kind != KStruct || dst.Kind != KStruct || dst.Struct.Class != nil || dst.Struct.External || dst.Struct.Implemented || len(dst.Struct.Fields) == 0 || Assignable(src, dst) {
		return false
	}
	for _, f := range dst.Struct.Fields {
		ft := NonNull(f.Type)
		if m := ci.Method(f.Name); m != nil {
			if ft.Kind != KFunc || !methodAdaptsAt(m.Type, ft.Func, depth) {
				return false
			}
			continue
		}
		sf := ClassField(ci, f.Name)
		switch {
		case sf == nil || sf.Private:
			if f.Optional {
				continue
			}
			return false
		case Assignable(sf.Type, f.Type):
		case sf.Type.Kind != KNullable && adaptsTo(sf.Type, ft, depth+1):
		default:
			return false
		}
	}
	return true
}

// ClassField is the property name of an instance of ci, of its class or
// one it extends.
func ClassField(ci *ClassInfo, name string) *Field {
	for k := ci; k != nil; k = k.Parent {
		if k.Struct == nil {
			continue
		}
		if f := fieldOf(k.Struct, name); f != nil {
			return f
		}
	}
	return nil
}

// methodAdapts reports whether a method of type m may stand for the
// function f of a port: it takes no more arguments than f gives, each
// of f's read as the method's, and gives what f gives, or an instance
// of a class that passes as it (topic(name) of a client, whose topic is
// a port's in turn).
func methodAdapts(m, f *Func) bool {
	return methodAdaptsAt(m, f, 0)
}

func methodAdaptsAt(m, f *Func, depth int) bool {
	if m.Rest || f.Rest || len(m.Params) > len(f.Params) || m.Async && !f.Async {
		return false
	}
	for i, mp := range m.Params {
		if !Assignable(f.Params[i], mp) && !ShapeConverts(f.Params[i], mp) {
			return false
		}
	}
	if f.Result.Kind == KVoid {
		return true
	}
	return Assignable(m.Result, f.Result) || ShapeConverts(m.Result, f.Result) || m.Result.Kind != KNullable && adaptsTo(m.Result, NonNull(f.Result), depth+1)
}

// ShapeConverts reports whether a value of the data type a is read as b
// through its properties: objects of each other's properties (one may
// leave out optional ones), arrays of such elements, or a Record and an
// object type of optional properties.
func ShapeConverts(a, b *Type) bool {
	return shapeConverts(a, b, 0)
}

func shapeConverts(a, b *Type, depth int) bool {
	if depth > 8 {
		return false
	}
	if Identical(a, b) || Assignable(a, b) {
		return true
	}
	if a.Kind == KNullable || b.Kind == KNullable {
		return b.Kind == KNullable && shapeConverts(NonNull(a), NonNull(b), depth+1)
	}
	plain := func(t *Type) bool {
		return t.Kind == KStruct && t.Struct.Class == nil && !t.Struct.External && !HasMethods(t)
	}
	switch {
	case a.Kind == KArray && b.Kind == KArray:
		return shapeConverts(a.Elem, b.Elem, depth+1)
	case a.Kind == KRecord && plain(b):
		// update: Record<string, never> read as { payloadJson?: string }:
		// the entries it has, of the properties' types.
		if !allOptional(b.Struct) {
			return false
		}
		for _, f := range b.Struct.Fields {
			if !shapeConverts(a.Elem, NonNull(f.Type), depth+1) && a.Elem.Kind != KVoid {
				return false
			}
		}
		return true
	case plain(a) && plain(b):
		for _, f := range b.Struct.Fields {
			g := fieldOf(a.Struct, f.Name)
			if g == nil {
				if !f.Optional {
					return false
				}
				continue
			}
			ft := f.Type
			if f.Optional {
				ft = NullableOf(ft)
			}
			gt := g.Type
			if g.Optional {
				gt = NullableOf(gt)
			}
			if !shapeConverts(gt, ft, depth+1) {
				return false
			}
		}
		return true
	}
	return false
}

// ClassFieldOf is the property name of the object type st.
func ClassFieldOf(st *Struct, name string) *Field {
	return fieldOf(st, name)
}
