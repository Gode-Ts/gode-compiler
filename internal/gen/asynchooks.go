package gen

func init() {
	helperDefs["godeAls"] = helperDef{deps: []string{"godeHeld"}, imports: []string{"context"}, code: `
// godeAlsFrame is a store of an AsyncLocalStorage, set by its run for the
// code it calls; parent is the frame run was called in.
type godeAlsFrame struct {
	parent *godeAlsFrame
	id     float64
	store  any
}

type godeAlsKey struct{}

// godeAlsCur is the frame of the code that holds godeMu for writing, which
// getStore reads; nil when no code holds it.
var godeAlsCur *godeAlsFrame

var godeAlsLast float64

func init() {
	godeAlsKeep = func(ctx context.Context) context.Context {
		if godeAlsCur == nil {
			return ctx
		}
		return context.WithValue(ctx, godeAlsKey{}, godeAlsCur)
	}
	godeAlsSwitch = func(ctx context.Context) {
		godeAlsCur = nil
		if ctx != nil {
			godeAlsCur, _ = ctx.Value(godeAlsKey{}).(*godeAlsFrame)
		}
	}
}

func godeAlsNew() float64 {
	godeAlsLast++
	return godeAlsLast
}

// godeAlsEnter sets store as id's for the code after it, in *ctx, which
// carries it to the awaits of the function, and returns the frame before.
func godeAlsEnter(ctx *context.Context, id float64, store any) any {
	outer := godeAlsCur
	f := &godeAlsFrame{parent: outer, id: id, store: store}
	if ctx != nil {
		*ctx = context.WithValue(*ctx, godeAlsKey{}, f)
	}
	godeAlsCur = f
	return outer
}

func godeAlsExit(outer any) {
	godeAlsCur, _ = outer.(*godeAlsFrame)
}

func godeAlsGet(id float64) any {
	for f := godeAlsCur; f != nil; f = f.parent {
		if f.id == id {
			return f.store
		}
	}
	return nil
}`}
}
