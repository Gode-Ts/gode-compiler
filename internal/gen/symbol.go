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
	helperDefs["godeClass"] = helperDef{code: `
// godeClass is a class of the program used as a value: JavaScript's
// function, which the program passes, compares and reads the name of.
type godeClass struct {
	name, extends string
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
}
