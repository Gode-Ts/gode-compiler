package gen

import (
	"fmt"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// Map and Set are *godeOrdMap[K, V] and *godeOrdSet[T]: entries in insertion
// order, which iteration visits live, as JavaScript does (an entry added
// during a for...of is visited, a deleted one is not). Their iterators,
// keys(), values() and entries(), are func() (T, bool), which return the
// next value until they are used up. The generated code does not range
// over functions, which needs Go 1.23.

func (g *gen) collectionType(t *check.Type) string {
	if t.Kind == check.KMap {
		g.helper("godeOrdMap")
		return "*godeOrdMap[" + g.goType(t.Key) + ", " + g.goType(t.Elem) + "]"
	}
	g.helper("godeOrdSet")
	return "*godeOrdSet[" + g.goType(t.Elem) + "]"
}

// newCollection writes new Map(entries) and new Set(values).
func (g *gen) newCollection(e *syntax.NewExpr) string {
	t := g.typeOf(e)
	g.collectionType(t)
	ctor := "godeNewSet[" + g.goType(t.Elem) + "]()"
	if t.Kind == check.KMap {
		ctor = "godeNewMap[" + g.goType(t.Key) + ", " + g.goType(t.Elem) + "]()"
	}
	if len(e.Args) == 0 {
		return ctor
	}
	from := g.expr(e.Args[0])
	at := g.typeOf(e.Args[0])
	m := g.temp()
	g.line("%s := %s", m, ctor)
	switch {
	case at.Kind == check.KMap:
		g.line("for it := %s.Iter(); it.Next(); {\n%s.Set(it.K, it.V)\n}", from, m)
	case at.Kind == check.KSet:
		g.line("for it := %s.Iter(); it.Next(); {\n%s.Add(it.K)\n}", from, m)
	case t.Kind == check.KMap:
		g.line("for _, kv := range %s {\n%s.Set(%s, %s)\n}", from, m,
			g.convert("kv.V0", at.Elem.Members[0], t.Key), g.convert("kv.V1", at.Elem.Members[1], t.Elem))
	default:
		g.line("for _, v := range %s {\n%s.Add(%s)\n}", from, m, g.convert("v", at.Elem, t.Elem))
	}
	return m
}

// collectionMethod writes a method call on a Map or a Set.
func (g *gen) collectionMethod(e *syntax.CallExpr, recvType *check.Type, method string) string {
	m := e.Fn.(*syntax.MemberExpr)
	all := append([]syntax.Expr{m.X}, e.Args...)
	key := recvType.Elem
	if recvType.Kind == check.KMap {
		key = recvType.Key
	}
	if method == "forEach" {
		recv := g.expr(m.X)
		arrow := e.Args[0].(*syntax.ArrowFunc)
		info := g.info.Arrows[arrow]
		params := []*check.Type{recvType.Elem, key}
		if recvType.Kind == check.KSet {
			params = params[:1]
		}
		fn := "godeMapForEach"
		if recvType.Kind == check.KSet {
			fn = "godeSetForEach"
		}
		if info.Type.Result != nil && info.Type.Result.Kind != check.KVoid {
			fn += "R" // the callback's result is dropped
		}
		return fn + "(" + recv + ", " + g.arrow(arrow, &check.Func{Params: params, Result: info.Type.Result}) + ")"
	}
	args := g.seq(len(all), func(i int) string {
		switch {
		case i == 0:
			return g.expr(all[0])
		case i == 1:
			return g.typedConst(g.valueAs(all[1], key), key)
		default:
			return g.typedConst(g.valueAs(all[i], recvType.Elem), recvType.Elem)
		}
	})
	recv := paren(args[0])
	switch method {
	case "get":
		t := g.typeOf(e)
		tmp := g.temp()
		g.line("var %s %s", tmp, g.goType(t))
		g.line("if v, ok := %s.Get(%s); ok {\n%s = %s\n}", recv, args[1], tmp, g.convert("v", recvType.Elem, t))
		return tmp
	case "set":
		return recv + ".Set(" + args[1] + ", " + args[2] + ")"
	case "add":
		return recv + ".Add(" + args[1] + ")"
	case "has":
		return recv + ".Has(" + args[1] + ")"
	case "delete":
		return recv + ".Delete(" + args[1] + ")"
	case "clear":
		return recv + ".Clear()"
	case "keys", "values", "entries":
		// Iterators, read live when iterated.
		switch {
		case recvType.Kind == check.KSet && method != "entries", method == "keys":
			return recv + ".KeyIter()"
		case method == "values":
			return recv + ".ValueIter()"
		}
		tt := g.typeOf(e).Elem
		fn := "godeMapEntries"
		if recvType.Kind == check.KSet {
			fn = "godeSetEntries"
		}
		return fmt.Sprintf("%s(%s, func(k %s, v %s) %s {\nreturn %s\n})", fn, recv, g.goType(tt.Members[0]), g.goType(tt.Members[1]), g.goType(tt), g.tupleLit([]string{"k", "v"}, tt))
	}
	panic("gen: unsupported collection method " + method)
}

// collectionElems writes the elements of a Map, as [key, value] tuples,
// or of a Set, as a new slice: [...m], Array.from(set).
func (g *gen) collectionElems(x string, t *check.Type) string {
	switch t.Kind {
	case check.KSet:
		return paren(x) + ".Values()"
	case check.KIter:
		g.helper("godeCollect")
		return "godeCollect(" + x + ")"
	}
	tt := check.TupleOf(t.Key, t.Elem)
	out := g.temp()
	g.line("%s := []%s{}", out, g.goType(tt))
	g.line("for it := %s.Iter(); it.Next(); {", paren(x))
	g.line("%s = append(%s, %s)", out, out, g.tupleLit([]string{"it.K", "it.V"}, tt))
	g.line("}")
	return out
}

// forOfCollection writes for (const x of set), for (const [k, v] of map)
// and for...of over an iterator, visiting the entries live.
func (g *gen) forOfCollection(s *syntax.ForOfStmt, iter string, it *check.Type) {
	syms := g.info.Defs[s]
	if it.Kind == check.KIter {
		next, ok := g.temp(), g.temp()
		g.line("%s := %s", next, iter)
		x := g.temp()
		if s.Names == nil {
			x = syms[0].GoName
			if g.reads[syms[0]] == 0 {
				x = "_"
			}
		}
		g.line("for %s, %s := %s(); %s; %s, %s = %s() {", x, ok, next, ok, x, ok, next)
		if s.Names != nil {
			g.line("_ = %s", x)
			g.destructure(syms, x)
		}
		g.loopBody(nil, s.Body.Stmts)
		g.line("}")
		return
	}
	cur := g.temp()
	g.line("for %s := %s.Iter(); %s.Next(); {", cur, paren(iter), cur)
	switch {
	case it.Kind == check.KSet:
		if g.reads[syms[0]] > 0 {
			g.line("%s := %s.K", syms[0].GoName, cur)
		}
	case s.Names != nil:
		for i, sym := range syms {
			if sym != nil && g.reads[sym] > 0 {
				g.line("%s := %s.%s", sym.GoName, cur, []string{"K", "V"}[i])
			}
		}
	case g.reads[syms[0]] > 0:
		g.line("%s := %s", syms[0].GoName, g.tupleLit([]string{cur + ".K", cur + ".V"}, syms[0].Type))
	}
	g.loopBody(nil, s.Body.Stmts)
	g.line("}")
}

func init() {
	helperDefs["godeOrdMap"] = helperDef{imports: []string{"math", "sort"}, deps: []string{"godeInspect"}, code: `
// godeOrdMap is a JavaScript Map: entries in insertion order, in a table
// whose deleted entries stay as holes. When holes are most of the table,
// a new table replaces it; the old one links to the new and records the
// holes it dropped, so that a running iteration moves on to the new one at
// the same entry, as V8's ordered hash tables do.
type godeOrdMap[K comparable, V any] struct {
	t     *godeOrdTable[K, V]
	index map[K]int
	n     int
	nan   int // 1 + the position of the NaN key
}

type godeOrdTable[K comparable, V any] struct {
	keys    []K
	vals    []V
	live    []bool
	next    *godeOrdTable[K, V]
	removed []int // the holes dropped when next replaced this table
	cleared bool  // replaced by clear()
}

func godeNewMap[K comparable, V any]() *godeOrdMap[K, V] {
	return &godeOrdMap[K, V]{t: &godeOrdTable[K, V]{}, index: map[K]int{}}
}

// key gives k as JavaScript compares it: -0 is 0, and NaN is one key.
func (m *godeOrdMap[K, V]) key(k K) (K, bool) {
	if f, ok := any(k).(float64); ok {
		if math.IsNaN(f) {
			return k, true
		}
		if f == 0 {
			return any(float64(0)).(K), false
		}
	}
	return k, false
}

func (m *godeOrdMap[K, V]) find(k K) int {
	k, nan := m.key(k)
	if nan {
		return m.nan - 1
	}
	if i, ok := m.index[k]; ok {
		return i
	}
	return -1
}

func (m *godeOrdMap[K, V]) Get(k K) (V, bool) {
	if i := m.find(k); i >= 0 {
		return m.t.vals[i], true
	}
	var zero V
	return zero, false
}

func (m *godeOrdMap[K, V]) Has(k K) bool { return m.find(k) >= 0 }

func (m *godeOrdMap[K, V]) Set(k K, v V) *godeOrdMap[K, V] {
	if i := m.find(k); i >= 0 {
		m.t.vals[i] = v
		return m
	}
	t := m.t
	k, nan := m.key(k)
	if nan {
		m.nan = len(t.keys) + 1
	} else {
		m.index[k] = len(t.keys)
	}
	t.keys = append(t.keys, k)
	t.vals = append(t.vals, v)
	t.live = append(t.live, true)
	m.n++
	return m
}

func (m *godeOrdMap[K, V]) Delete(k K) bool {
	i := m.find(k)
	if i < 0 {
		return false
	}
	t := m.t
	if _, nan := m.key(k); nan {
		m.nan = 0
	} else {
		delete(m.index, t.keys[i])
	}
	var zk K
	var zv V
	t.keys[i], t.vals[i], t.live[i] = zk, zv, false
	m.n--
	if len(t.keys) > 16 && m.n < len(t.keys)/2 {
		m.compact()
	}
	return true
}

// compact replaces the table with one without holes.
func (m *godeOrdMap[K, V]) compact() {
	old := m.t
	t := &godeOrdTable[K, V]{keys: make([]K, 0, m.n), vals: make([]V, 0, m.n), live: make([]bool, 0, m.n)}
	for i, live := range old.live {
		if !live {
			old.removed = append(old.removed, i)
			continue
		}
		j := len(t.keys)
		if f, ok := any(old.keys[i]).(float64); ok && math.IsNaN(f) {
			m.nan = j + 1
		} else {
			m.index[old.keys[i]] = j
		}
		t.keys = append(t.keys, old.keys[i])
		t.vals = append(t.vals, old.vals[i])
		t.live = append(t.live, true)
	}
	old.keys, old.vals, old.live = nil, nil, nil
	old.next, m.t = t, t
}

func (m *godeOrdMap[K, V]) Clear() {
	old := m.t
	old.keys, old.vals, old.live = nil, nil, nil
	old.cleared = true
	old.next = &godeOrdTable[K, V]{}
	m.t = old.next
	clear(m.index)
	m.n, m.nan = 0, 0
}

func (m *godeOrdMap[K, V]) Len() int { return m.n }

// godeOrdIter visits the entries of a map live: an entry added before it
// gets there is visited, one deleted is not.
type godeOrdIter[K comparable, V any] struct {
	t   *godeOrdTable[K, V]
	pos int
	K   K
	V   V
}

func (m *godeOrdMap[K, V]) Iter() *godeOrdIter[K, V] { return &godeOrdIter[K, V]{t: m.t} }

// Next moves to the next entry, K and V, and reports whether there is one.
func (it *godeOrdIter[K, V]) Next() bool {
	for it.t.next != nil {
		if it.t.cleared {
			it.pos = 0
		} else {
			it.pos -= sort.SearchInts(it.t.removed, it.pos)
		}
		it.t = it.t.next
	}
	for it.pos < len(it.t.keys) {
		i := it.pos
		it.pos++
		if it.t.live[i] {
			it.K, it.V = it.t.keys[i], it.t.vals[i]
			return true
		}
	}
	return false
}

// KeyIter is m.keys(): the next key until there is none.
func (m *godeOrdMap[K, V]) KeyIter() func() (K, bool) {
	it := m.Iter()
	return func() (K, bool) {
		if it.Next() {
			return it.K, true
		}
		var zero K
		return zero, false
	}
}

// ValueIter is m.values().
func (m *godeOrdMap[K, V]) ValueIter() func() (V, bool) {
	it := m.Iter()
	return func() (V, bool) {
		if it.Next() {
			return it.V, true
		}
		var zero V
		return zero, false
	}
}

// godeMapEntries is m.entries(): mk makes each [key, value].
func godeMapEntries[K comparable, V, T any](m *godeOrdMap[K, V], mk func(K, V) T) func() (T, bool) {
	it := m.Iter()
	return func() (T, bool) {
		if it.Next() {
			return mk(it.K, it.V), true
		}
		var zero T
		return zero, false
	}
}

// godeMapForEach is m.forEach(f).
func godeMapForEach[K comparable, V any](m *godeOrdMap[K, V], f func(V, K)) {
	for it := m.Iter(); it.Next(); {
		f(it.V, it.K)
	}
}

// godeMapForEachR is m.forEach(f) with an f that returns a value.
func godeMapForEachR[K comparable, V, R any](m *godeOrdMap[K, V], f func(V, K) R) {
	for it := m.Iter(); it.Next(); {
		f(it.V, it.K)
	}
}

func (m *godeOrdMap[K, V]) Keys() []K {
	out := make([]K, 0, m.n)
	for it := m.Iter(); it.Next(); {
		out = append(out, it.K)
	}
	return out
}

// MarshalJSON writes {}, as JSON.stringify does with a Map.
func (m *godeOrdMap[K, V]) MarshalJSON() ([]byte, error) { return []byte("{}"), nil }

// String writes the Map as console.log does.
func (m *godeOrdMap[K, V]) String() string {
	parts := make([]string, 0, m.n)
	for it := m.Iter(); it.Next(); {
		parts = append(parts, godeInspect(it.K)+" => "+godeInspect(it.V))
	}
	return godeInspectList("Map("+godeInspect(float64(m.n))+") {", "}", parts)
}
`}
	helperDefs["godeOrdSet"] = helperDef{deps: []string{"godeOrdMap", "godeInspect"}, code: `
// godeOrdSet is a JavaScript Set: values in insertion order.
type godeOrdSet[T comparable] struct{ m *godeOrdMap[T, struct{}] }

func godeNewSet[T comparable]() *godeOrdSet[T] { return &godeOrdSet[T]{godeNewMap[T, struct{}]()} }

func (s *godeOrdSet[T]) Add(v T) *godeOrdSet[T] {
	s.m.Set(v, struct{}{})
	return s
}

func (s *godeOrdSet[T]) Has(v T) bool                      { return s.m.Has(v) }
func (s *godeOrdSet[T]) Delete(v T) bool                   { return s.m.Delete(v) }
func (s *godeOrdSet[T]) Clear()                            { s.m.Clear() }
func (s *godeOrdSet[T]) Len() int                          { return s.m.Len() }
func (s *godeOrdSet[T]) Values() []T                       { return s.m.Keys() }
func (s *godeOrdSet[T]) Iter() *godeOrdIter[T, struct{}]   { return s.m.Iter() }
func (s *godeOrdSet[T]) KeyIter() func() (T, bool)         { return s.m.KeyIter() }

// godeSetEntries is s.entries(): [value, value].
func godeSetEntries[T comparable, E any](s *godeOrdSet[T], mk func(T, T) E) func() (E, bool) {
	next := s.KeyIter()
	return func() (E, bool) {
		if v, ok := next(); ok {
			return mk(v, v), true
		}
		var zero E
		return zero, false
	}
}

// godeSetForEach is s.forEach(f).
func godeSetForEach[T comparable](s *godeOrdSet[T], f func(T)) {
	for it := s.Iter(); it.Next(); {
		f(it.K)
	}
}

// godeSetForEachR is s.forEach(f) with an f that returns a value.
func godeSetForEachR[T comparable, R any](s *godeOrdSet[T], f func(T) R) {
	for it := s.Iter(); it.Next(); {
		f(it.K)
	}
}

// MarshalJSON writes {}, as JSON.stringify does with a Set.
func (s *godeOrdSet[T]) MarshalJSON() ([]byte, error) { return []byte("{}"), nil }

// String writes the Set as console.log does.
func (s *godeOrdSet[T]) String() string {
	parts := make([]string, 0, s.m.n)
	for it := s.Iter(); it.Next(); {
		parts = append(parts, godeInspect(it.K))
	}
	return godeInspectList("Set("+godeInspect(float64(s.m.n))+") {", "}", parts)
}
`}
	helperDefs["godeCollect"] = helperDef{code: `
// godeCollect reads an iterator to its end: [...m.keys()].
func godeCollect[T any](next func() (T, bool)) []T {
	var out []T
	for v, ok := next(); ok; v, ok = next() {
		out = append(out, v)
	}
	if out == nil {
		out = []T{}
	}
	return out
}`}
	helperDefs["godeInspect"] = helperDef{imports: []string{"fmt", "strings"}, deps: []string{"godeLogNum", "godeJSON"}, code: `
// godeInspect writes a value inside a Map or Set as console.log does:
// strings quoted, numbers as JavaScript writes them.
func godeInspect(v any) string {
	switch v := v.(type) {
	case string:
		q := "'"
		switch {
		case !strings.Contains(v, "'"):
		case !strings.Contains(v, "\""):
			q = "\""
		case !strings.Contains(v, "` + "`" + `"):
			q = "` + "`" + `"
		}
		r := strings.NewReplacer("\\", "\\\\", "\n", "\\n", "\t", "\\t", "\r", "\\r", "\b", "\\b", "\f", "\\f", "\v", "\\v", q, "\\"+q)
		return q + r.Replace(v) + q
	case float64:
		return godeLogNum(v)
	case bool:
		if v {
			return "true"
		}
		return "false"
	case fmt.Stringer:
		return v.String()
	}
	return godeJSON(v)
}

// godeInspectList joins the parts within open and close on one line when
// it is short enough, else one part a line, as console.log does.
func godeInspectList(open, close string, parts []string) string {
	if len(parts) == 0 {
		return open + close
	}
	if len(parts) > 100 {
		more := len(parts) - 100
		parts = append(parts[:100:100], fmt.Sprintf("... %d more item%s", more, map[bool]string{true: "", false: "s"}[more == 1]))
	}
	total := len(parts) + len(parts) + len(open)
	multiline := false
	for _, p := range parts {
		total += len(p)
		multiline = multiline || strings.Contains(p, "\n")
	}
	if total+10 <= 80 && !multiline {
		return open + " " + strings.Join(parts, ", ") + " " + close
	}
	for i, p := range parts {
		parts[i] = strings.ReplaceAll(p, "\n", "\n  ")
	}
	return open + "\n  " + strings.Join(parts, ",\n  ") + "\n" + close
}
`}
}
