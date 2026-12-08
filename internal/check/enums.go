package check

import (
	"math"
	"strconv"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// Enums are their values: Level.Debug is the number or string it stands
// for, the type Level is number (string for a string enum), Level[n] of a
// numeric enum reads a record of the member names by value, and Color, a
// string enum used as a value, a record of its members, for
// Object.values(Color).

type enumInfo struct {
	decl   *syntax.EnumDecl
	str    bool
	nums   map[string]float64
	strs   map[string]string
	names  string // the record of names by value, when used
	values string // the record of members, when used
}

func (c *Checker) declareEnums(files []*syntax.File) {
	c.enums = map[string]*enumInfo{}
	for _, f := range files {
		c.path = f.Path
		for _, d := range f.Enums {
			if c.enums[d.Name] != nil {
				c.errorf(d.Pos, "GODE_BIND_001", "duplicate symbol %q", d.Name)
				continue
			}
			c.enums[d.Name] = c.enumValues(d)
		}
	}
	if len(c.enums) == 0 {
		return
	}
	for _, f := range files {
		c.path = f.Path
		rewrite := func(e syntax.Expr) syntax.Expr { return c.enumExpr(e) }
		for _, fd := range f.Funcs {
			syntax.Rewrite(fd, rewrite)
		}
		for _, s := range f.Stmts {
			syntax.Rewrite(s, rewrite)
		}
		for _, cd := range f.Classes {
			syntax.Rewrite(cd, rewrite)
		}
	}
	// The records the program reads, first among the module variables.
	for _, f := range files {
		var pre []syntax.Stmt
		for _, d := range f.Enums {
			ei := c.enums[d.Name]
			if ei == nil || ei.decl != d {
				continue
			}
			if ei.names != "" {
				var props []*syntax.Prop
				for _, m := range d.Members {
					props = append(props, &syntax.Prop{Pos: m.Pos, Key: num(ei.nums[m.Name]), Value: &syntax.StringLit{Pos: m.Pos, Value: m.Name}})
				}
				pre = append(pre, recordVar(d.Pos, ei.names, "string", props))
			}
			if ei.values != "" {
				var props []*syntax.Prop
				for _, m := range d.Members {
					props = append(props, &syntax.Prop{Pos: m.Pos, Key: m.Name, Value: &syntax.StringLit{Pos: m.Pos, Value: ei.strs[m.Name]}})
				}
				pre = append(pre, recordVar(d.Pos, ei.values, "string", props))
			}
		}
		f.Stmts = append(pre, f.Stmts...)
	}
}

func recordVar(pos syntax.Pos, name, elem string, props []*syntax.Prop) *syntax.VarStmt {
	str := &syntax.TypeExpr{Pos: pos, Kind: syntax.TypeName, Name: "string"}
	t := &syntax.TypeExpr{Pos: pos, Kind: syntax.TypeName, Name: "Record", Args: []*syntax.TypeExpr{str, {Pos: pos, Kind: syntax.TypeName, Name: elem}}}
	return &syntax.VarStmt{Pos: pos, Const: true, Name: name, Type: t, Value: &syntax.ObjectLit{Pos: pos, Props: props}}
}

// num is a number as JavaScript writes it as a property key.
func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// enumValues computes the members' values: numbers counting up from the
// last one written, or the strings written.
func (c *Checker) enumValues(d *syntax.EnumDecl) *enumInfo {
	ei := &enumInfo{decl: d, nums: map[string]float64{}, strs: map[string]string{}}
	next, strs, nums := 0.0, 0, 0
	for _, m := range d.Members {
		switch v := m.Value.(type) {
		case nil:
			if strs > 0 {
				c.errorf(m.Pos, "GODE_TYPE_002", "enum member %s needs a value", m.Name)
			}
			ei.nums[m.Name] = next
			nums++
		case *syntax.StringLit:
			ei.strs[m.Name] = v.Value
			strs++
			continue
		default:
			n, ok := c.enumConst(m.Value, ei)
			if !ok {
				c.errorf(m.Pos, "GODE_SUBSET_001", "enum member %s needs a constant value: a number, a string, or arithmetic on them and earlier members", m.Name)
			}
			ei.nums[m.Name] = n
			nums++
		}
		next = ei.nums[m.Name] + 1
	}
	if strs > 0 && nums > 0 {
		c.errorf(d.Pos, "GODE_SUBSET_001", "enum %s mixes numbers and strings", d.Name)
	}
	ei.str = strs > 0
	return ei
}

// enumConst folds a numeric member value.
func (c *Checker) enumConst(e syntax.Expr, ei *enumInfo) (float64, bool) {
	switch e := e.(type) {
	case *syntax.NumberLit:
		return e.Value, true
	case *syntax.Ident:
		v, ok := ei.nums[e.Name]
		return v, ok
	case *syntax.MemberExpr:
		if id, ok := e.X.(*syntax.Ident); ok {
			if other := c.enums[id.Name]; other != nil {
				v, ok := other.nums[e.Name]
				return v, ok
			}
			if id.Name == ei.decl.Name {
				v, ok := ei.nums[e.Name]
				return v, ok
			}
		}
	case *syntax.UnaryExpr:
		x, ok := c.enumConst(e.X, ei)
		switch e.Op {
		case "-":
			return -x, ok
		case "+":
			return x, ok
		case "~":
			return float64(^int32(toInt32(x))), ok
		}
	case *syntax.BinaryExpr:
		x, ok1 := c.enumConst(e.X, ei)
		y, ok2 := c.enumConst(e.Y, ei)
		if !ok1 || !ok2 {
			return 0, false
		}
		a, b := toInt32(x), toInt32(y)
		switch e.Op {
		case "+":
			return x + y, true
		case "-":
			return x - y, true
		case "*":
			return x * y, true
		case "/":
			return x / y, true
		case "%":
			return math.Mod(x, y), true
		case "**":
			return math.Pow(x, y), true
		case "<<":
			return float64(a << (uint32(b) & 31)), true
		case ">>":
			return float64(a >> (uint32(b) & 31)), true
		case ">>>":
			return float64(uint32(a) >> (uint32(b) & 31)), true
		case "&":
			return float64(a & b), true
		case "|":
			return float64(a | b), true
		case "^":
			return float64(a ^ b), true
		}
	}
	return 0, false
}

func toInt32(x float64) int32 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return 0
	}
	return int32(uint32(int64(math.Mod(math.Trunc(x), 4294967296))))
}

// enumExpr writes the uses of enums: E.A as its value, E[n] as a read of
// the names record, E alone as the members record.
func (c *Checker) enumExpr(e syntax.Expr) syntax.Expr {
	switch x := e.(type) {
	case *syntax.MemberExpr:
		id, ok := x.X.(*syntax.Ident)
		if !ok || x.Optional {
			return e
		}
		ei := c.enums[id.Name]
		if ei == nil {
			return e
		}
		if v, ok := ei.strs[x.Name]; ok {
			return &syntax.StringLit{Pos: x.Pos, Value: v}
		}
		if v, ok := ei.nums[x.Name]; ok {
			return &syntax.NumberLit{Pos: x.Pos, Text: num(v), Value: v}
		}
		c.errorf(x.Pos, "GODE_TYPE_002", "%s has no member %s", id.Name, x.Name)
		return &syntax.NullLit{Pos: x.Pos}
	case *syntax.IndexExpr:
		id, ok := x.X.(*syntax.Ident)
		if !ok || c.enums[id.Name] == nil {
			return e
		}
		ei := c.enums[id.Name]
		if ei.str {
			c.errorf(x.Pos, "GODE_SUBSET_001", "%s[...] is supported on numeric enums, for the name of a value", id.Name)
			return e
		}
		if ei.names == "" {
			ei.names = "gode_enum_" + id.Name + "_names"
		}
		str := &syntax.CallExpr{Pos: x.Pos, Fn: &syntax.Ident{Pos: x.Pos, Name: "String"}, Args: []syntax.Expr{x.Index}}
		return &syntax.IndexExpr{Pos: x.Pos, X: &syntax.Ident{Pos: id.Pos, Name: ei.names}, Index: str}
	case *syntax.Ident:
		ei := c.enums[x.Name]
		if ei == nil {
			return e
		}
		if !ei.str {
			c.errorf(x.Pos, "GODE_SUBSET_001", "a numeric enum is supported as E.Member and E[value], not as a value of its own")
			return e
		}
		if ei.values == "" {
			ei.values = "gode_enum_" + x.Name
		}
		return &syntax.Ident{Pos: x.Pos, Name: ei.values}
	}
	return e
}
