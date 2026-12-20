package gen

func init() {
	helperDefs["godeSymbol"] = helperDef{imports: []string{"sync"}, code: `
// godeSymbol is a JavaScript symbol: two are the same only if they are
// one, as Symbol.for gives for a key.
type godeSymbol struct {
	desc    string
	hasDesc bool
	key     bool // in the registry, of Symbol.for
}

var (
	godeSymbolsMu sync.Mutex
	godeSymbols   = map[string]*godeSymbol{}
)

// godeSymbolNew is Symbol(description), or Symbol() without one.
func godeSymbolNew(desc string, has bool) *godeSymbol {
	return &godeSymbol{desc: desc, hasDesc: has}
}

// godeSymbolFor is Symbol.for(key): the registry's symbol for key, made
// on first use.
func godeSymbolFor(key string) *godeSymbol {
	godeSymbolsMu.Lock()
	defer godeSymbolsMu.Unlock()
	s := godeSymbols[key]
	if s == nil {
		s = &godeSymbol{desc: key, hasDesc: true, key: true}
		godeSymbols[key] = s
	}
	return s
}

// String is String(symbol): Symbol(description).
func (s *godeSymbol) String() string { return "Symbol(" + s.desc + ")" }

// GodeSym is how console.log writes it.
func (s *godeSymbol) GodeSym() string { return s.String() }

// GodeNoJSON: JSON leaves it out.
func (s *godeSymbol) GodeNoJSON() {}

// Description is symbol.description, undefined for Symbol().
func (s *godeSymbol) Description() *string {
	if !s.hasDesc {
		return nil
	}
	d := s.desc
	return &d
}

// KeyFor is Symbol.keyFor(symbol): its key in the registry, or undefined.
func (s *godeSymbol) KeyFor() *string {
	if !s.key {
		return nil
	}
	return s.Description()
}
`}
}

func init() {
	helperDefs["godeClass"] = helperDef{imports: []string{"fmt", "sync"}, deps: []string{"godeSymbol", "godeNamedError", "godeStructAs"}, code: `
// godeClass is a class of the program used as a value: JavaScript's
// function, which the program passes, compares and reads the name of.
type godeClass struct {
	name, extends string
	// props are the properties Object.defineProperty gave it, by their
	// symbol.
	props map[any]*godeClassProp
	// ctors are the class as each class type it passes as.
	ctors map[string]*godeCtor
	// statics are its static methods, and those of the classes it
	// extends, by name.
	statics map[string]any
}

// GodeStatic is the static method key of the class, as c.render reads it.
func (c *godeClass) GodeStatic(key string) (any, bool) {
	if key == "name" {
		return c.name, true
	}
	f, ok := c.statics[key]
	return f, ok
}

// GodeStatic is the static method key of the class.
func (c *godeCtor) GodeStatic(key string) (any, bool) {
	if c == nil {
		return nil, false
	}
	return c.class.GodeStatic(key)
}

type godeClassProp struct {
	value        any
	configurable bool
}

// godeDecorate makes c: the class, its decorators run on it.
func godeDecorate(c *godeClass, decorate func(c *godeClass)) *godeClass {
	decorate(c)
	return c
}

// godeCtor is a class as a class type, new (...) => T: new makes a T,
// as the type reads the class's instances.
type godeCtor struct {
	class *godeClass
	new   func(args []any) (any, error)
}

func (c *godeCtor) GodeClassValue() string { return c.class.GodeClassValue() }
func (c *godeCtor) GodeNoJSON()            {}

// godeCtorOf is v, a class held as unknown, as a class type that reads
// its static methods; nil if v is not a class.
func godeCtorOf(v any) *godeCtor {
	switch c := v.(type) {
	case *godeCtor:
		return c
	case *godeClass:
		return godeCtorFor(c, "", nil)
	}
	return nil
}

// godeArgAt is the i-th of the arguments a, undefined (nil) past them.
func godeArgAt(a []any, i int) any {
	if i < len(a) {
		return a[i]
	}
	return nil
}

// godeArgsFrom is the arguments a from the i-th on.
func godeArgsFrom(a []any, i int) []any {
	if i < len(a) {
		return a[i:]
	}
	return nil
}

// godeClassOf is the class a class value holds.
func godeClassOf(v any) *godeClass {
	switch c := v.(type) {
	case *godeClass:
		return c
	case *godeCtor:
		if c != nil {
			return c.class
		}
	}
	return nil
}

var godeCtorsMu sync.Mutex

// godeCtorFor is the class c as a class type of Go key: one for each, so
// that === and indexOf find it.
func godeCtorFor(c *godeClass, key string, new func(args []any) (any, error)) *godeCtor {
	godeCtorsMu.Lock()
	defer godeCtorsMu.Unlock()
	if k := c.ctors[key]; k != nil {
		return k
	}
	if c.ctors == nil {
		c.ctors = map[string]*godeCtor{}
	}
	k := &godeCtor{class: c, new: new}
	c.ctors[key] = k
	return k
}

// godeDefineProperty is Object.defineProperty(c, key, { value }): it
// throws TypeError for a key defined before, not configurable.
func godeDefineProperty(c *godeClass, key *godeSymbol, value any, configurable bool) error {
	if p := c.props[key]; p != nil && !p.configurable {
		return &godeNamedError{"TypeError", "Cannot redefine property: " + key.String()}
	}
	if c.props == nil {
		c.props = map[any]*godeClassProp{}
	}
	c.props[key] = &godeClassProp{value: value, configurable: configurable}
	return nil
}

// godeClassGet is c[key], undefined (T's zero value) if it has none.
func godeClassGet[T any](c *godeClass, key *godeSymbol) T {
	var zero T
	p := c.props[key]
	if p == nil || p.value == nil {
		return zero
	}
	v, ok := p.value.(T)
	if !ok {
		if v, ok := godeStructAs[T](p.value); ok {
			return v
		}
		panic(fmt.Sprintf("gode: %s[%s] holds a %T, read as a %T", c.name, key, p.value, zero))
	}
	return v
}

// godeClassGetPtr is c[key] of a primitive type, nil if it has none.
func godeClassGetPtr[T any](c *godeClass, key *godeSymbol) *T {
	p := c.props[key]
	if p == nil || p.value == nil {
		return nil
	}
	v, ok := p.value.(T)
	if !ok {
		var zero T
		panic(fmt.Sprintf("gode: %s[%s] holds a %T, read as a %T", c.name, key, p.value, zero))
	}
	return &v
}

// GodeClassValue is how console.log writes it: [class Name extends
// Parent].
func (c *godeClass) GodeClassValue() string {
	if c.extends != "" {
		return "[class " + c.name + " extends " + c.extends + "]"
	}
	return "[class " + c.name + "]"
}

// GodeNoJSON: JSON leaves it out, as a function.
func (c *godeClass) GodeNoJSON() {}
`}
	helperDefs["godeSymbolGet"] = helperDef{imports: []string{"fmt"}, deps: []string{"godeClass"}, code: `
// godeSymbolGet is (v as Record<symbol, T>)[key]: what Object.defineProperty
// gave a class under key, undefined (T's zero value) for anything else.
func godeSymbolGet[T any](v any, key *godeSymbol) T {
	var zero T
	c := godeClassOf(v)
	if c == nil {
		return zero
	}
	p := c.props[key]
	if p == nil || p.value == nil {
		return zero
	}
	if t, ok := p.value.(T); ok {
		return t
	}
	if t, ok := godeStructAs[T](p.value); ok {
		return t
	}
	panic(fmt.Sprintf("gode: %s[%s] holds a %T, read as a %T", c.name, key, p.value, zero))
}
`}
	helperDefs["godeStructAs"] = helperDef{imports: []string{"reflect"}, code: `
// godeStructAs is v, an object of one type, as an object of another, T,
// as TypeScript reads an object by the properties of the type it is read
// as: a copy of what v has of them. It reports false unless both are
// objects.
func godeStructAs[T any](v any) (T, bool) {
	var zero T
	out, ok := godeStructValue(reflect.ValueOf(v), reflect.TypeFor[T]())
	if !ok {
		return zero, false
	}
	return out.Interface().(T), true
}

func godeStructValue(v reflect.Value, t reflect.Type) (reflect.Value, bool) {
	if !v.IsValid() {
		return reflect.Zero(t), true
	}
	if v.Type().AssignableTo(t) {
		out := reflect.New(t).Elem()
		out.Set(v)
		return out, true
	}
	if v.Kind() != reflect.Pointer || t.Kind() != reflect.Pointer || v.Type().Elem().Kind() != reflect.Struct || t.Elem().Kind() != reflect.Struct {
		return reflect.Value{}, false
	}
	if v.IsNil() {
		return reflect.Zero(t), true
	}
	out := reflect.New(t.Elem())
	godeStructFill(out.Elem(), v.Elem())
	return out, true
}

// godeStructFill sets the properties of dst, a struct, to those of src it
// has: those of an interface dst extends, which Go embeds, too.
func godeStructFill(dst, src reflect.Value) {
	t := dst.Type()
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.Anonymous && f.Type.Kind() == reflect.Struct {
			godeStructFill(dst.Field(i), src)
			continue
		}
		if !f.IsExported() {
			continue
		}
		sf := src.FieldByName(f.Name)
		if !sf.IsValid() {
			continue
		}
		if fv, ok := godeStructValue(sf, f.Type); ok {
			dst.Field(i).Set(fv)
		}
	}
}
`}
}
