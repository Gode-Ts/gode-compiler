package compiler

import (
	_ "embed"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/diagnostics"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

//go:embed zentra/transactional.ts
var zentraTransactionalSource []byte

// zentraTransactional writes each method of f's classes decorated with
// @Transactional(options) of @zentra-os/decorators as Zentra runs it: its
// body in this.prisma.$transaction(async (tx) => { ... }, options), with
// this.prisma's models, its properties but those of $, read from tx:
//
//	@Transactional({ timeout: 15_000 })
//	async find(id: string) { return this.prisma.note.findFirst(...) }
//
// is
//
//	async find(id: string) {
//	  return this.prisma.$transaction(async (__zentraTx) => {
//	    return __zentraTx.note.findFirst(...)
//	  }, { timeout: 15_000 })
//	}
//
// Zentra routes this.prisma to the transaction with AsyncLocalStorage,
// which reaches the methods the body calls too; gode's routing reaches
// the body's own this.prisma.
func zentraTransactional(f *syntax.File) diagnostics.List {
	names := map[string]bool{}
	for _, imp := range f.Imports {
		if imp.Source != zentraDecorators || imp.TypeOnly {
			continue
		}
		for i, n := range imp.Names {
			if n != "Transactional" {
				continue
			}
			as := n
			if i < len(imp.Locals) {
				as = imp.Locals[i]
			}
			names[as] = true
		}
	}
	if len(names) == 0 {
		return nil
	}
	var diags diagnostics.List
	errorf := func(pos syntax.Pos, format string, args ...any) {
		diags = append(diags, diagnostics.Errorf(f.Path, diagnostics.Position{Line: pos.Line, Column: pos.Col}, "GODE_SUBSET_001", format, args...))
	}
	for _, cd := range f.Classes {
		for _, m := range cd.Methods {
			var keep []syntax.Expr
			var options []syntax.Expr
			found := false
			for _, d := range m.Decorators {
				call, ok := d.(*syntax.CallExpr)
				if !ok {
					keep = append(keep, d)
					continue
				}
				if id, ok := call.Fn.(*syntax.Ident); !ok || !names[id.Name] {
					keep = append(keep, d)
					continue
				}
				found, options = true, call.Args
			}
			if !found {
				continue
			}
			m.Decorators = keep
			switch {
			case len(options) > 1:
				errorf(m.Pos, "@Transactional takes its options")
				continue
			case !m.Async || m.Static || m.Kind != "method" || m.Body == nil:
				errorf(m.Pos, "@Transactional runs an async method of an instance, which %s is not", m.Name)
				continue
			}
			pos := m.Body.Pos
			const tx = "__zentraTx"
			prisma := func() *syntax.MemberExpr {
				return &syntax.MemberExpr{Pos: pos, X: &syntax.Ident{Pos: pos, Name: "this"}, Name: "prisma"}
			}
			syntax.Rewrite(m.Body, func(e syntax.Expr) syntax.Expr {
				model, ok := e.(*syntax.MemberExpr)
				if !ok || strings.HasPrefix(model.Name, "$") {
					return e
				}
				of, ok := model.X.(*syntax.MemberExpr)
				if !ok || of.Optional || of.Name != "prisma" {
					return e
				}
				if this, ok := of.X.(*syntax.Ident); !ok || this.Name != "this" {
					return e
				}
				return &syntax.MemberExpr{Pos: model.Pos, X: &syntax.Ident{Pos: of.Pos, Name: tx}, Name: model.Name, Optional: model.Optional}
			})
			// The arrow returns what the method does: a body that only
			// throws returns the method's type, as TypeScript reads it.
			run := &syntax.ArrowFunc{Pos: pos, Async: true, Params: []*syntax.Param{{Pos: pos, Name: tx}}, Body: m.Body, Result: syntax.Clone(m.Result)}
			call := &syntax.CallExpr{Pos: pos, Fn: &syntax.MemberExpr{Pos: pos, X: prisma(), Name: "$transaction"}, Args: append([]syntax.Expr{run}, options...)}
			m.Body = &syntax.Block{Pos: pos, Stmts: []syntax.Stmt{&syntax.ReturnStmt{Pos: pos, Value: call}}}
		}
	}
	return diags
}
