package compiler

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// prismaTxArrays writes the array form of Prisma's $transaction,
//
//	const [total, rows] = await prisma.$transaction([
//	  prisma.user.count({ where }),
//	  prisma.user.findMany({ where, take: 10 }),
//	])
//
// as its callback form, which runs the queries one after another in one
// transaction as the array form does:
//
//	prisma.$transaction(async (tx) => [await tx.user.count({ where }),
//	  await tx.user.findMany({ where, take: 10 })] as const)
//
// Each element must be a query of the client the $transaction is of
// (client.model.operation(...)); other arrays are left as they are.
func prismaTxArrays(f *syntax.File) {
	syntax.Rewrite(f, func(e syntax.Expr) syntax.Expr {
		call, ok := e.(*syntax.CallExpr)
		if !ok || len(call.Args) != 1 || len(call.TypeArgs) > 0 {
			return e
		}
		fn, ok := call.Fn.(*syntax.MemberExpr)
		if !ok || fn.Name != "$transaction" || fn.Optional || !refExpr(fn.X) {
			return e
		}
		arg := call.Args[0]
		if a, ok := arg.(*syntax.AssertExpr); ok && a.Op == "const" {
			arg = a.X
		}
		arr, ok := arg.(*syntax.ArrayLit)
		if !ok || len(arr.Elems) == 0 {
			return e
		}
		const tx = "__godeTx"
		elems := make([]syntax.Expr, len(arr.Elems))
		for i, el := range arr.Elems {
			q, ok := el.(*syntax.CallExpr)
			if !ok || q.Tagged {
				return e
			}
			op, ok := q.Fn.(*syntax.MemberExpr)
			if !ok || op.Optional {
				return e
			}
			model, ok := op.X.(*syntax.MemberExpr)
			if !ok || model.Optional || !sameRef(model.X, fn.X) {
				return e
			}
			onTx := &syntax.CallExpr{Pos: q.Pos, Fn: &syntax.MemberExpr{Pos: op.Pos, X: &syntax.MemberExpr{Pos: model.Pos, X: &syntax.Ident{Pos: model.Pos, Name: tx}, Name: model.Name}, Name: op.Name}, Args: q.Args, TypeArgs: q.TypeArgs}
			elems[i] = &syntax.AwaitExpr{Pos: q.Pos, X: onTx}
		}
		body := &syntax.AssertExpr{Pos: arr.Pos, X: &syntax.ArrayLit{Pos: arr.Pos, Elems: elems}, Op: "const"}
		cb := &syntax.ArrowFunc{Pos: arr.Pos, Async: true, Params: []*syntax.Param{{Pos: arr.Pos, Name: tx}}, Expr: body}
		return &syntax.CallExpr{Pos: call.Pos, Fn: call.Fn, Args: []syntax.Expr{cb}}
	})
}

// refExpr reports whether e is a name or a chain of properties of one,
// as prisma or this.prisma.
func refExpr(e syntax.Expr) bool {
	switch e := e.(type) {
	case *syntax.Ident:
		return true
	case *syntax.MemberExpr:
		return !e.Optional && refExpr(e.X)
	}
	return false
}

// sameRef reports whether a and b are the same name or chain of
// properties of one.
func sameRef(a, b syntax.Expr) bool {
	switch a := a.(type) {
	case *syntax.Ident:
		bi, ok := b.(*syntax.Ident)
		return ok && a.Name == bi.Name
	case *syntax.MemberExpr:
		bm, ok := b.(*syntax.MemberExpr)
		return ok && !a.Optional && !bm.Optional && a.Name == bm.Name && sameRef(a.X, bm.X)
	}
	return false
}
