package syntax

import "reflect"

// Rewrite replaces, under n, every expression e by fn(e), from the
// outside in: fn sees an expression before the ones in it.
func Rewrite(n any, fn func(Expr) Expr) {
	rewriteValue(reflect.ValueOf(n), fn)
}

func rewriteValue(v reflect.Value, fn func(Expr) Expr) {
	switch v.Kind() {
	case reflect.Interface:
		if v.IsNil() {
			return
		}
		if v.Type() == exprType && v.CanSet() {
			if e, ok := v.Interface().(Expr); ok {
				if r := fn(e); r != e {
					v.Set(reflect.ValueOf(r))
				}
			}
		}
		rewriteValue(v.Elem(), fn)
	case reflect.Pointer:
		if !v.IsNil() {
			rewriteValue(v.Elem(), fn)
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				rewriteValue(v.Field(i), fn)
			}
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			rewriteValue(v.Index(i), fn)
		}
	}
}
