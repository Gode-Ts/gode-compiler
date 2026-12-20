// Package prisma reads a Prisma schema (schema.prisma) for gode, which
// compiles the client Prisma generates from it: the program's TypeScript
// of the client, the types of what a query returns by its select and
// include, and the schema the runtime builds the SQL from.
package prisma

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// Schema is a schema.prisma: its models and enums, and the database.
type Schema struct {
	Provider string `json:"provider"`
	// URLEnv is the variable of env("...") the datasource's url reads;
	// URL the url when it is written.
	URLEnv string   `json:"urlEnv,omitempty"`
	URL    string   `json:"url,omitempty"`
	Models []*Model `json:"models"`
	Enums  []*Enum  `json:"enums"`

	models map[string]*Model
	enums  map[string]*Enum
}

// Model is a model: a table.
type Model struct {
	Name string `json:"name"`
	// DBName is the table, @@map's or the name; Schema @@schema's.
	DBName     string   `json:"dbName"`
	Schema     string   `json:"schema,omitempty"`
	Fields     []*Field `json:"fields"`
	PrimaryKey []string `json:"primaryKey"`
	// Uniques are the sets of fields @@unique and @unique make unique,
	// with the name a where of them takes (a_b, or name:).
	Uniques []*Unique `json:"uniques"`

	fields map[string]*Field
}

// Unique is a set of fields that is unique, and the key of a where of
// them (the field itself for one).
type Unique struct {
	Name   string   `json:"name"`
	Fields []string `json:"fields"`
}

// Field kinds.
const (
	Scalar = "scalar"
	EnumK  = "enum"
	Object = "object"
)

// Field is a field of a model: a column, or a relation.
type Field struct {
	Name   string `json:"name"`
	DBName string `json:"dbName"`
	// Type is the scalar (String, Int, ...), the enum or the model.
	Type     string `json:"type"`
	Kind     string `json:"kind"`
	List     bool   `json:"list,omitempty"`
	Optional bool   `json:"optional,omitempty"`
	ID       bool   `json:"id,omitempty"`
	// UniqueF is @unique.
	UniqueF   bool     `json:"unique,omitempty"`
	UpdatedAt bool     `json:"updatedAt,omitempty"`
	Default   *Default `json:"default,omitempty"`
	// DBType is the native type of @db.X, as Date, Timestamptz, Decimal.
	DBType   string    `json:"dbType,omitempty"`
	Relation *Relation `json:"relation,omitempty"`
	// Ignored is @ignore: the client leaves it out.
	Ignored bool `json:"ignored,omitempty"`
}

// Default is @default(...): a function of Prisma's (cuid, uuid, now,
// autoincrement, dbgenerated, ...) or a value.
type Default struct {
	Func  string `json:"func,omitempty"`
	Args  []any  `json:"args,omitempty"`
	Value any    `json:"value,omitempty"`
	// Set marks a Default with a Value, which may be nil for [] (an
	// empty list).
	Set bool `json:"set,omitempty"`
}

// Relation is @relation: the name both sides share, and, on the side that
// holds the foreign key, its fields and the fields they reference.
type Relation struct {
	Name       string   `json:"name,omitempty"`
	Fields     []string `json:"fields,omitempty"`
	References []string `json:"references,omitempty"`
	OnDelete   string   `json:"onDelete,omitempty"`
}

// Enum is an enum: a type of the database.
type Enum struct {
	Name   string   `json:"name"`
	DBName string   `json:"dbName"`
	Values []string `json:"values"`
	// DBValues are the values @map gives, by value.
	DBValues map[string]string `json:"dbValues,omitempty"`
}

// Model is the model of the name, nil if none.
func (s *Schema) Model(name string) *Model { return s.models[name] }

// Enum is the enum of the name, nil if none.
func (s *Schema) Enum(name string) *Enum { return s.enums[name] }

// Field is the field of the name, nil if none.
func (m *Model) Field(name string) *Field { return m.fields[name] }

// Scalars are the fields that are columns, in order.
func (m *Model) Scalars() []*Field {
	var out []*Field
	for _, f := range m.Fields {
		if f.Kind != Object && !f.Ignored {
			out = append(out, f)
		}
	}
	return out
}

// Parse reads a schema.prisma.
func Parse(src string) (*Schema, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	s := &Schema{models: map[string]*Model{}, enums: map[string]*Enum{}}
	for !p.done() {
		if p.peek().kind == tNL {
			p.next()
			continue
		}
		kw := p.next()
		if kw.kind != tIdent {
			return nil, p.errf(kw, "expected a block, got %q", kw.text)
		}
		name := p.next()
		if name.kind != tIdent {
			return nil, p.errf(name, "expected the name of the %s", kw.text)
		}
		if err := p.expect("{"); err != nil {
			return nil, err
		}
		body, err := p.block()
		if err != nil {
			return nil, err
		}
		switch kw.text {
		case "model":
			m, err := modelOf(name.text, body)
			if err != nil {
				return nil, err
			}
			s.Models = append(s.Models, m)
			s.models[m.Name] = m
		case "enum":
			e := &Enum{Name: name.text, DBName: name.text}
			for _, line := range body {
				if len(line) == 0 {
					continue
				}
				if line[0].text == "@@" {
					if a := attrOf(line[1:]); a.name == "map" && len(a.pos) > 0 {
						e.DBName = fmt.Sprint(a.pos[0])
					}
					continue
				}
				e.Values = append(e.Values, line[0].text)
				if len(line) > 1 && line[1].text == "@" {
					if a := attrOf(line[2:]); a.name == "map" && len(a.pos) > 0 {
						if e.DBValues == nil {
							e.DBValues = map[string]string{}
						}
						e.DBValues[line[0].text] = fmt.Sprint(a.pos[0])
					}
				}
			}
			s.Enums = append(s.Enums, e)
			s.enums[e.Name] = e
		case "datasource":
			for _, line := range body {
				if len(line) >= 3 && line[1].text == "=" {
					switch line[0].text {
					case "provider":
						s.Provider = line[2].text
					case "url":
						if line[2].text == "env" && len(line) >= 5 {
							s.URLEnv = line[4].text
						} else {
							s.URL = line[2].text
						}
					}
				}
			}
		}
	}
	for _, m := range s.Models {
		for _, f := range m.Fields {
			switch {
			case s.models[f.Type] != nil:
				f.Kind = Object
			case s.enums[f.Type] != nil:
				f.Kind = EnumK
			default:
				f.Kind = Scalar
			}
		}
	}
	return s, nil
}

func modelOf(name string, body [][]token) (*Model, error) {
	m := &Model{Name: name, DBName: name, fields: map[string]*Field{}}
	var uniques []*Unique
	for _, line := range body {
		if len(line) == 0 {
			continue
		}
		if line[0].text == "@@" {
			a := attrOf(line[1:])
			switch a.name {
			case "map":
				if len(a.pos) > 0 {
					m.DBName = fmt.Sprint(a.pos[0])
				}
			case "schema":
				if len(a.pos) > 0 {
					m.Schema = fmt.Sprint(a.pos[0])
				}
			case "id", "unique":
				fields := fieldNames(a)
				u := &Unique{Name: strings.Join(fields, "_"), Fields: fields}
				if n, ok := a.named["name"]; ok {
					u.Name = fmt.Sprint(n)
				}
				if a.name == "id" {
					m.PrimaryKey = fields
					uniques = append([]*Unique{u}, uniques...)
				} else {
					uniques = append(uniques, u)
				}
			}
			continue
		}
		if len(line) < 2 || line[0].kind != tIdent || line[1].kind != tIdent {
			return nil, fmt.Errorf("model %s: cannot read the field at line %d", name, line[0].line)
		}
		f := &Field{Name: line[0].text, DBName: line[0].text, Type: line[1].text}
		i := 2
		if f.Type == "Unsupported" {
			// Unsupported("..."): a column the client does not read.
			f.Ignored = true
			for i < len(line) && line[i].text != ")" {
				i++
			}
			i++
		}
		for i < len(line) && (line[i].text == "?" || line[i].text == "[" || line[i].text == "]") {
			switch line[i].text {
			case "?":
				f.Optional = true
			case "[":
				f.List = true
			}
			i++
		}
		for i < len(line) {
			if line[i].text != "@" {
				i++
				continue
			}
			j := i + 1
			for j < len(line) && line[j].text != "@" || j < len(line) && insideParens(line, i+1, j) {
				j++
			}
			a := attrOf(line[i+1 : j])
			switch {
			case a.name == "id":
				f.ID = true
			case a.name == "unique":
				f.UniqueF = true
			case a.name == "updatedAt":
				f.UpdatedAt = true
			case a.name == "map":
				if len(a.pos) > 0 {
					f.DBName = fmt.Sprint(a.pos[0])
				}
			case a.name == "ignore":
				f.Ignored = true
			case a.name == "default":
				if len(a.pos) > 0 {
					switch v := a.pos[0].(type) {
					case call:
						f.Default = &Default{Func: v.name, Args: v.args}
					default:
						f.Default = &Default{Value: v, Set: true}
					}
				}
			case a.name == "relation":
				r := &Relation{}
				if len(a.pos) > 0 {
					r.Name = fmt.Sprint(a.pos[0])
				}
				if n, ok := a.named["name"]; ok {
					r.Name = fmt.Sprint(n)
				}
				r.Fields = stringsOf(a.named["fields"])
				r.References = stringsOf(a.named["references"])
				if d, ok := a.named["onDelete"]; ok {
					r.OnDelete = fmt.Sprint(d)
				}
				f.Relation = r
			case strings.HasPrefix(a.name, "db."):
				f.DBType = strings.TrimPrefix(a.name, "db.")
			}
			i = j
		}
		m.Fields = append(m.Fields, f)
		m.fields[f.Name] = f
	}
	for _, f := range m.Fields {
		if f.ID {
			m.PrimaryKey = []string{f.Name}
			uniques = append([]*Unique{{Name: f.Name, Fields: []string{f.Name}}}, uniques...)
		}
	}
	for _, f := range m.Fields {
		if f.UniqueF {
			uniques = append(uniques, &Unique{Name: f.Name, Fields: []string{f.Name}})
		}
	}
	m.Uniques = uniques
	return m, nil
}

// insideParens reports whether the token at j is inside parentheses opened
// after from.
func insideParens(line []token, from, j int) bool {
	depth := 0
	for k := from; k < j; k++ {
		switch line[k].text {
		case "(":
			depth++
		case ")":
			depth--
		}
	}
	return depth > 0
}

func fieldNames(a attr) []string {
	if v, ok := a.named["fields"]; ok {
		return stringsOf(v)
	}
	if len(a.pos) > 0 {
		return stringsOf(a.pos[0])
	}
	return nil
}

func stringsOf(v any) []string {
	list, _ := v.([]any)
	var out []string
	for _, x := range list {
		switch y := x.(type) {
		case call:
			// [createdAt(sort: Desc)]: the field.
			out = append(out, y.name)
		default:
			out = append(out, fmt.Sprint(y))
		}
	}
	return out
}

// attr is an attribute: its name, and its arguments, positional and by
// name. Values are strings, float64s, bools, identifiers (as ident),
// lists ([]any) and calls.
type attr struct {
	name  string
	pos   []any
	named map[string]any
}

type ident string

func (i ident) String() string { return string(i) }

type call struct {
	name string
	args []any
}

func attrOf(toks []token) attr {
	a := attr{named: map[string]any{}}
	if len(toks) == 0 {
		return a
	}
	a.name = toks[0].text
	if len(toks) < 2 || toks[1].text != "(" {
		return a
	}
	p := &parser{toks: toks[2:]}
	for !p.done() && p.peek().text != ")" {
		if p.peek().kind == tIdent && p.at(1).text == ":" {
			key := p.next().text
			p.next()
			a.named[key] = p.value()
		} else {
			a.pos = append(a.pos, p.value())
		}
		if p.peek().text == "," {
			p.next()
		}
	}
	return a
}

// value reads a value of an attribute's arguments.
func (p *parser) value() any {
	t := p.next()
	switch {
	case t.kind == tString:
		return t.text
	case t.kind == tNumber:
		n, _ := strconv.ParseFloat(t.text, 64)
		return n
	case t.text == "[":
		var list []any
		for !p.done() && p.peek().text != "]" {
			list = append(list, p.value())
			if p.peek().text == "," {
				p.next()
			}
		}
		p.next()
		if list == nil {
			list = []any{}
		}
		return list
	case t.kind == tIdent:
		switch t.text {
		case "true":
			return true
		case "false":
			return false
		}
		if p.peek().text == "(" {
			p.next()
			c := call{name: t.text}
			for !p.done() && p.peek().text != ")" {
				if p.peek().kind == tIdent && p.at(1).text == ":" {
					p.next()
					p.next()
				}
				c.args = append(c.args, p.value())
				if p.peek().text == "," {
					p.next()
				}
			}
			p.next()
			return c
		}
		return ident(t.text)
	}
	return nil
}

const (
	tIdent = iota
	tString
	tNumber
	tPunct
	tNL
)

type token struct {
	kind int
	text string
	line int
}

func lex(src string) ([]token, error) {
	var out []token
	line := 1
	rs := []rune(src)
	for i := 0; i < len(rs); {
		r := rs[i]
		switch {
		case r == '\n':
			out = append(out, token{tNL, "\n", line})
			line++
			i++
		case unicode.IsSpace(r):
			i++
		case r == '/' && i+1 < len(rs) && rs[i+1] == '/':
			for i < len(rs) && rs[i] != '\n' {
				i++
			}
		case r == '"':
			j := i + 1
			var b strings.Builder
			for j < len(rs) && rs[j] != '"' {
				if rs[j] == '\\' && j+1 < len(rs) {
					j++
				}
				b.WriteRune(rs[j])
				j++
			}
			if j >= len(rs) {
				return nil, fmt.Errorf("line %d: a string is not closed", line)
			}
			out = append(out, token{tString, b.String(), line})
			i = j + 1
		case r == '@':
			if i+1 < len(rs) && rs[i+1] == '@' {
				out = append(out, token{tPunct, "@@", line})
				i += 2
			} else {
				out = append(out, token{tPunct, "@", line})
				i++
			}
		case unicode.IsDigit(r) || r == '-' && i+1 < len(rs) && unicode.IsDigit(rs[i+1]):
			j := i + 1
			for j < len(rs) && (unicode.IsDigit(rs[j]) || rs[j] == '.') {
				j++
			}
			out = append(out, token{tNumber, string(rs[i:j]), line})
			i = j
		case unicode.IsLetter(r) || r == '_':
			j := i + 1
			for j < len(rs) && (unicode.IsLetter(rs[j]) || unicode.IsDigit(rs[j]) || rs[j] == '_' || rs[j] == '.') {
				j++
			}
			out = append(out, token{tIdent, string(rs[i:j]), line})
			i = j
		default:
			out = append(out, token{tPunct, string(r), line})
			i++
		}
	}
	return out, nil
}

type parser struct {
	toks []token
	i    int
}

func (p *parser) done() bool { return p.i >= len(p.toks) }

func (p *parser) peek() token { return p.at(0) }

func (p *parser) at(k int) token {
	if p.i+k >= len(p.toks) {
		return token{kind: tPunct}
	}
	return p.toks[p.i+k]
}

func (p *parser) next() token {
	t := p.peek()
	p.i++
	return t
}

func (p *parser) expect(text string) error {
	if t := p.next(); t.text != text {
		return p.errf(t, "expected %q, got %q", text, t.text)
	}
	return nil
}

func (p *parser) errf(t token, format string, args ...any) error {
	return fmt.Errorf("line %d: %s", t.line, fmt.Sprintf(format, args...))
}

// block reads the lines of a block up to its }, without the newlines.
func (p *parser) block() ([][]token, error) {
	var lines [][]token
	var cur []token
	depth := 0
	for !p.done() {
		t := p.next()
		switch {
		case t.text == "}" && depth == 0:
			if len(cur) > 0 {
				lines = append(lines, cur)
			}
			return lines, nil
		case t.kind == tNL && depth == 0:
			if len(cur) > 0 {
				lines = append(lines, cur)
			}
			cur = nil
			continue
		case t.kind == tNL:
			continue
		case t.text == "(" || t.text == "[" || t.text == "{":
			depth++
		case t.text == ")" || t.text == "]" || t.text == "}":
			depth--
		}
		cur = append(cur, t)
	}
	return nil, fmt.Errorf("a block is not closed")
}
