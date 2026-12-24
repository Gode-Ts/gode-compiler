package compiler

import (
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// zentraProviderLists types a file's lists of Zentra providers,
//
//	export const tasksProviders = [
//	  TaskRepositoryAdapter,
//	  { provide: clockToken, useFactory: () => new SystemClock() },
//	  ...taskHandlers,
//	] as const
//
// as readonly ZentraProviderRegistration[], and reports whether it typed
// one: TypeScript reads such a list as the union of its elements, which
// gode reads only where a type is expected of it. A list is one of
// top-level consts of an array literal, as const or not and without a
// type, of names (classes), provider objects ({ provide, ... }) and
// spreads of other lists (or of another file's ...Providers, typed in its
// own), that holds a provider object, is a ...Providers of a file that
// imports Zentra, is set as a providers property, or is spread into
// another list.
func zentraProviderLists(f *syntax.File, zentra bool) bool {
	type list struct {
		v       *syntax.VarStmt
		lit     *syntax.ArrayLit
		objects bool
		spreads []string
	}
	lists := map[string]*list{}
	var order []*list
	for _, s := range f.Stmts {
		v, ok := s.(*syntax.VarStmt)
		if !ok || !v.Const || v.Type != nil || v.Name == "" || v.Value == nil {
			continue
		}
		x := v.Value
		if a, ok := x.(*syntax.AssertExpr); ok && a.Op == "const" {
			x = a.X
		}
		lit, ok := x.(*syntax.ArrayLit)
		if !ok || len(lit.Elems) == 0 {
			continue
		}
		l := &list{v: v, lit: lit}
		for _, el := range lit.Elems {
			switch e := el.(type) {
			case *syntax.Ident:
			case *syntax.ObjectLit:
				if !providerObject(e) {
					l = nil
				} else {
					l.objects = true
				}
			case *syntax.SpreadExpr:
				id, ok := e.X.(*syntax.Ident)
				if !ok {
					l = nil
				} else {
					l.spreads = append(l.spreads, id.Name)
				}
			default:
				l = nil
			}
			if l == nil {
				break
			}
		}
		if l != nil {
			lists[v.Name] = l
			order = append(order, l)
		}
	}
	if len(lists) == 0 {
		return false
	}
	typed := map[string]bool{}
	for _, l := range order {
		if l.objects || zentra && providersName(l.v.Name) {
			typed[l.v.Name] = true
		}
	}
	// Set as providers: { providers: list } or { providers }.
	syntax.Walk(f, func(x any) bool {
		if o, ok := x.(*syntax.ObjectLit); ok {
			for _, p := range o.Props {
				if id, ok := p.Value.(*syntax.Ident); ok && p.Key == "providers" && lists[id.Name] != nil {
					typed[id.Name] = true
				}
			}
		}
		return true
	})
	// A list that spreads what is not a list is left as it is, except a
	// ...Providers of another file's, which is typed in its own file.
	open := map[string]bool{}
	for _, l := range order {
		for _, s := range l.spreads {
			if lists[s] == nil && !providersName(s) {
				open[l.v.Name] = true
				delete(typed, l.v.Name)
			}
		}
	}
	// A list read elsewhere too, exported or read as other than a spread
	// of a list or a providers property, keeps its own type, unless it
	// holds provider objects or is a ...Providers: a list of handlers
	// that a module's commandHandlers spreads as well.
	refs, listUses := map[string]int{}, map[string]int{}
	syntax.Walk(f, func(x any) bool {
		switch e := x.(type) {
		case *syntax.Ident:
			if lists[e.Name] != nil {
				refs[e.Name]++
			}
		case *syntax.ObjectLit:
			for _, p := range e.Props {
				if id, ok := p.Value.(*syntax.Ident); ok && p.Key == "providers" && lists[id.Name] != nil {
					listUses[id.Name]++
				}
			}
		}
		return true
	})
	for _, l := range order {
		for _, s := range l.spreads {
			listUses[s]++
		}
	}
	shared := func(name string) bool {
		l := lists[name]
		return !l.objects && !providersName(name) && (l.v.Exported || refs[name] > listUses[name])
	}
	// What a typed list spreads is a list too.
	for changed := true; changed; {
		changed = false
		for _, l := range order {
			if !typed[l.v.Name] {
				continue
			}
			for _, s := range l.spreads {
				if lists[s] != nil && !typed[s] && !open[s] && !shared(s) {
					typed[s], changed = true, true
				}
			}
		}
	}
	if len(typed) == 0 {
		return false
	}
	for _, l := range order {
		if !typed[l.v.Name] {
			continue
		}
		written := zentraParse(f, "const __zentraProviders: readonly __ZentraProviderRegistration[] = []\n", l.v.Pos, nil)
		l.v.Type = written.Stmts[0].(*syntax.VarStmt).Type
		l.v.Value = l.lit
	}
	return true
}

// providersName reports whether name, as written or with the suffix of
// its workspace package (tasksProviders_tasks), is a ...providers or
// ...Providers.
func providersName(name string) bool {
	if strings.HasSuffix(strings.ToLower(name), "providers") {
		return true
	}
	i := strings.LastIndex(name, "_")
	return i > 0 && strings.HasSuffix(strings.ToLower(name[:i]), "providers")
}

// providerObject reports whether o is a provider object of Zentra's:
// { provide, useClass | useFactory | useValue, inject? }.
func providerObject(o *syntax.ObjectLit) bool {
	provide, use := false, false
	for _, p := range o.Props {
		switch p.Key {
		case "provide":
			provide = true
		case "useClass", "useFactory", "useValue", "useExisting":
			use = true
		case "inject", "scope":
		default:
			return false
		}
	}
	return provide && use
}
