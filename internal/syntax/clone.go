package syntax

import "reflect"

// Clone returns a deep copy of n, a node of the syntax tree: a generic
// function is checked once for each instance, on a copy of its own.
// Nodes reached twice are copied once.
func Clone[T any](n T) T {
	seen := map[reflect.Value]reflect.Value{}
	return cloneValue(reflect.ValueOf(n), seen).Interface().(T)
}

func cloneValue(v reflect.Value, seen map[reflect.Value]reflect.Value) reflect.Value {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return v
		}
		if c, ok := seen[v]; ok {
			return c
		}
		c := reflect.New(v.Type().Elem())
		seen[v] = c
		c.Elem().Set(cloneValue(v.Elem(), seen))
		return c
	case reflect.Interface:
		if v.IsNil() {
			return v
		}
		c := reflect.New(v.Type()).Elem()
		c.Set(cloneValue(v.Elem(), seen))
		return c
	case reflect.Struct:
		c := reflect.New(v.Type()).Elem()
		c.Set(v)
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				c.Field(i).Set(cloneValue(v.Field(i), seen))
			}
		}
		return c
	case reflect.Slice:
		if v.IsNil() {
			return v
		}
		c := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := 0; i < v.Len(); i++ {
			c.Index(i).Set(cloneValue(v.Index(i), seen))
		}
		return c
	}
	return v
}
