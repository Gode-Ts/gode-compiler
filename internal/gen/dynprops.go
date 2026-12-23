package gen

// Properties and calls of values the program holds as unknown: a class's
// static methods read through a class type or from unknown, an object's
// property after "k" in v, and a function called with arguments of other
// types, as JavaScript reads and calls them.

func init() {
	helperDefs["godeGetProp"] = helperDef{imports: []string{"reflect", "strings"}, deps: []string{"godeObjectAs"}, code: `
// godeGetProp is v.key of an unknown v: a class's static method, an
// object's property or its method bound to it, an entry of a Record;
// undefined (nil) otherwise.
func godeGetProp(v any, key string) any {
	if p, ok := v.(interface{ GodeProp(string) (any, bool) }); ok {
		// A Result: value or error, isOk, isErr.
		if x, has := p.GodeProp(key); has {
			return x
		}
		return nil
	}
	if s, ok := v.(interface{ GodeStatic(string) (any, bool) }); ok {
		f, _ := s.GodeStatic(key)
		return f
	}
	if r, ok := v.(interface{ GetAny(string) any }); ok {
		return r.GetAny(key)
	}
	rv := reflect.ValueOf(v)
	if !rv.IsValid() {
		return nil
	}
	if rv.Kind() == reflect.Map && rv.Type().Key().Kind() == reflect.String {
		if e := rv.MapIndex(reflect.ValueOf(key).Convert(rv.Type().Key())); e.IsValid() {
			return e.Interface()
		}
		return nil
	}
	if rv.Kind() != reflect.Pointer || rv.IsNil() || rv.Elem().Kind() != reflect.Struct || key == "" {
		return nil
	}
	st := rv.Elem()
	for i := 0; i < st.NumField(); i++ {
		f := st.Type().Field(i)
		if !f.IsExported() || godeFieldKey(f) != key {
			continue
		}
		fv := st.Field(i)
		switch fv.Kind() {
		case reflect.Pointer, reflect.Interface, reflect.Func, reflect.Map, reflect.Slice:
			if fv.IsNil() {
				return nil
			}
		}
		return fv.Interface()
	}
	if m := godeMethodByKey(rv, key); m.IsValid() {
		return m.Interface()
	}
	return nil
}`}

	helperDefs["godeDynCall"] = helperDef{imports: []string{"context", "encoding/json", "reflect", "strings"}, deps: []string{"godeNamedError", "godeNull"}, code: `
var (
	godeCtxType = reflect.TypeOf((*context.Context)(nil)).Elem()
	godeErrType = reflect.TypeOf((*error)(nil)).Elem()
)

// godeDynCall calls fn, a function the program holds as unknown, with
// args, each read as its parameter's type: with ctx first if it takes a
// context, its error returned.
func godeDynCall(ctx context.Context, fn any, args []any) (any, error) {
	if c, ok := fn.(interface{ GodeStatic(string) (any, bool) }); ok {
		// A class is called with new.
		name, _ := c.GodeStatic("name")
		return nil, &godeNamedError{"TypeError", "Class constructor " + name.(string) + " cannot be invoked without 'new'"}
	}
	rv := reflect.ValueOf(fn)
	if !rv.IsValid() || rv.Kind() != reflect.Func || rv.IsNil() {
		return nil, &godeNamedError{"TypeError", "value is not a function"}
	}
	ft := rv.Type()
	var in []reflect.Value
	i0 := 0
	if ft.NumIn() > 0 && ft.In(0) == godeCtxType {
		in = append(in, reflect.ValueOf(&ctx).Elem())
		i0 = 1
	}
	for i := i0; i < ft.NumIn(); i++ {
		if ft.IsVariadic() && i == ft.NumIn()-1 {
			for j := i - i0; j < len(args); j++ {
				in = append(in, godeValueAs(args[j], ft.In(i).Elem()))
			}
			break
		}
		var a any
		if i-i0 < len(args) {
			a = args[i-i0]
		}
		in = append(in, godeValueAs(a, ft.In(i)))
	}
	var res any
	var err error
	for _, o := range rv.Call(in) {
		if o.Type() == godeErrType {
			if !o.IsNil() {
				err = o.Interface().(error)
			}
			continue
		}
		res = o.Interface()
	}
	return res, err
}

// godeValueAs is a, an argument of any type, as a value of t: itself when
// it is one, a number or string converted, a function called through
// godeDynCall, an object's struct of its keys each as its field's type,
// else what JSON makes of it; t's zero value for undefined.
func godeValueAs(a any, t reflect.Type) reflect.Value {
	if a == nil {
		return reflect.Zero(t)
	}
	av := reflect.ValueOf(a)
	switch {
	case av.Type().AssignableTo(t):
		v := reflect.New(t).Elem()
		v.Set(av)
		return v
	case t.Kind() == reflect.Func && av.Kind() == reflect.Func:
		return godeFuncValue(av, t)
	case av.Kind() != reflect.Pointer && av.Type().ConvertibleTo(t) && av.Kind() == t.Kind():
		return av.Convert(t)
	case t.Kind() == reflect.Pointer && av.Type().AssignableTo(t.Elem()):
		p := reflect.New(t.Elem())
		p.Elem().Set(av)
		return p
	}
	if r, ok := a.(interface {
		GetAny(string) any
		HasAny(string) bool
	}); ok {
		// An object for a struct: its keys, functions and class instances
		// as they are, which JSON would lose ({ ...context, zentra }).
		st := t
		if st.Kind() == reflect.Pointer {
			st = st.Elem()
		}
		if st.Kind() == reflect.Struct {
			p := reflect.New(st)
			godeFillStruct(p.Elem(), r)
			if t.Kind() == reflect.Pointer {
				return p
			}
			return p.Elem()
		}
	}
	v := reflect.New(t)
	if data, err := json.Marshal(a); err == nil {
		_ = json.Unmarshal(data, v.Interface())
	}
	return v.Elem()
}

// godeFillStruct sets the fields of the struct v that the object r has a
// key of, each to its value as the field's type; those of an embedded
// struct too.
func godeFillStruct(v reflect.Value, r interface {
	GetAny(string) any
	HasAny(string) bool
}) {
	st := v.Type()
	for i := 0; i < st.NumField(); i++ {
		f, fv := st.Field(i), v.Field(i)
		if !fv.CanSet() {
			continue
		}
		if f.Anonymous {
			switch {
			case f.Type.Kind() == reflect.Struct:
				godeFillStruct(fv, r)
			case f.Type.Kind() == reflect.Pointer && f.Type.Elem().Kind() == reflect.Struct:
				p := reflect.New(f.Type.Elem())
				godeFillStruct(p.Elem(), r)
				fv.Set(p)
			}
			continue
		}
		key, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if k := f.Tag.Get("godekey"); k != "" {
			key = k
		}
		if key == "" || key == "-" || !r.HasAny(key) {
			continue
		}
		x := r.GetAny(key)
		if x == nil || x == godeNull {
			continue
		}
		fv.Set(godeValueAs(x, f.Type))
	}
}

// godeFuncValue is the function src as a function of type ft: a call of
// it calls src with its arguments, and reads what src gives as ft's
// results.
func godeFuncValue(src reflect.Value, ft reflect.Type) reflect.Value {
	return reflect.MakeFunc(ft, func(args []reflect.Value) []reflect.Value {
		ctx := context.Background()
		rest := args
		if ft.NumIn() > 0 && ft.In(0) == godeCtxType {
			if c, ok := args[0].Interface().(context.Context); ok && c != nil {
				ctx = c
			}
			rest = args[1:]
		}
		as := make([]any, len(rest))
		for i, a := range rest {
			as[i] = a.Interface()
		}
		res, err := godeDynCall(ctx, src.Interface(), as)
		outs := make([]reflect.Value, ft.NumOut())
		throws := false
		for i := range outs {
			ot := ft.Out(i)
			if ot == godeErrType {
				throws = true
				outs[i] = reflect.Zero(ot)
				if err != nil {
					outs[i] = reflect.ValueOf(&err).Elem()
				}
				continue
			}
			outs[i] = godeValueAs(res, ot)
		}
		if err != nil && !throws {
			panic(err)
		}
		return outs
	})
}`}

	helperDefs["godeFuncAs"] = helperDef{imports: []string{"reflect"}, deps: []string{"godeDynCall"}, code: `
// godeFuncAs is fn, a function the program holds as unknown, as a
// function of type F; nil if it is not there.
func godeFuncAs[F any](fn any) F {
	var zero F
	if fn == nil {
		return zero
	}
	if f, ok := fn.(F); ok {
		return f
	}
	rv := reflect.ValueOf(fn)
	if rv.Kind() != reflect.Func || rv.IsNil() {
		return zero
	}
	return godeFuncValue(rv, reflect.TypeOf(zero)).Interface().(F)
}`}
}
