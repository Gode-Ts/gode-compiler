package syntax

import "reflect"

// Walk calls fn on n and then, while fn returns true, on every node
// under it, in source order.
func Walk(n any, fn func(any) bool) {
	walkValue(reflect.ValueOf(n), fn)
}

var (
	exprType = reflect.TypeOf((*Expr)(nil)).Elem()
	stmtType = reflect.TypeOf((*Stmt)(nil)).Elem()
)

func walkValue(v reflect.Value, fn func(any) bool) {
	switch v.Kind() {
	case reflect.Interface:
		if !v.IsNil() {
			walkValue(v.Elem(), fn)
		}
	case reflect.Pointer:
		if v.IsNil() {
			return
		}
		if t := v.Type(); t.Implements(exprType) || t.Implements(stmtType) {
			if !fn(v.Interface()) {
				return
			}
		}
		walkValue(v.Elem(), fn)
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				walkValue(v.Field(i), fn)
			}
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			walkValue(v.Index(i), fn)
		}
	}
}
