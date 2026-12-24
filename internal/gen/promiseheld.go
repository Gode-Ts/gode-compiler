package gen

import (
	"fmt"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

func init() {
	helperDefs["godePromise"] = helperDef{deps: []string{"godeHeld", "godeCatch", "godeTimers"}, imports: []string{"context", "reflect", "sync"}, code: `
// godePromise is a promise the program holds: of new Promise(executor),
// or of an async call Promise.race started. It settles once, with a value
// or an error; await waits for it, letting go of the module lock.
type godePromise[T any] struct {
	once sync.Once
	done chan struct{}
	v    T
	err  error
}

func godePending[T any]() *godePromise[T] {
	return &godePromise[T]{done: make(chan struct{})}
}

func (p *godePromise[T]) resolve(v T) {
	p.once.Do(func() {
		p.v = v
		close(p.done)
	})
}

func (p *godePromise[T]) reject(err error) {
	p.once.Do(func() {
		p.err = err
		close(p.done)
	})
}

func (p *godePromise[T]) settled() <-chan struct{} { return p.done }

func (p *godePromise[T]) result() (any, error) { return p.v, p.err }

// godeNewPromise is new Promise(exec): exec runs at once; an error it
// throws rejects the promise.
func godeNewPromise[T any](exec func(func(T), func(error))) *godePromise[T] {
	p := godePending[T]()
	if err := godeCatch(func() { exec(p.resolve, p.reject) }); err != nil {
		p.reject(err)
	}
	return p
}

// godePromiseAwait is await p: what p resolves to, or the error it rejects with.
func godePromiseAwait[T any](ctx context.Context, p *godePromise[T]) (T, error) {
	select {
	case <-p.done:
	default:
		godeWait(ctx)
		<-p.done
		godeResume(ctx)
	}
	return p.v, p.err
}

func godePromiseAwait0[T any](ctx context.Context, p *godePromise[T]) error {
	_, err := godePromiseAwait(ctx, p)
	return err
}

// godeStartPromise starts f, an async call of Promise.race, as void f()
// does, and gives the promise of its result.
func godeStartPromise[T any](ctx context.Context, f func(context.Context) (T, error)) *godePromise[T] {
	p := godePending[T]()
	godeDetach(ctx, func(c context.Context) error {
		v, err := f(c)
		if err != nil {
			p.reject(err)
		} else {
			p.resolve(v)
		}
		return nil
	})
	return p
}

func godeStartPromise0(ctx context.Context, f func(context.Context) error) *godePromise[struct{}] {
	return godeStartPromise(ctx, func(c context.Context) (struct{}, error) { return struct{}{}, f(c) })
}

// godeRunPromise is const p = f() of an async f awaited later: gode runs
// async code in order, so f runs where p is made, and its result, or the
// error it raises, settles p; await p gives it.
func godeRunPromise[T any](ctx context.Context, f func(context.Context) (T, error)) *godePromise[T] {
	p := godePending[T]()
	if v, err := f(ctx); err != nil {
		p.reject(err)
	} else {
		p.resolve(v)
	}
	return p
}

func godeRunPromise0(ctx context.Context, f func(context.Context) error) *godePromise[struct{}] {
	return godeRunPromise(ctx, func(c context.Context) (struct{}, error) { return struct{}{}, f(c) })
}

type godeSettler interface {
	settled() <-chan struct{}
	result() (any, error)
}

// godeRace is Promise.race: the result of the first of ps to settle, the
// first of them already settled if any is.
func godeRace(ctx context.Context, ps ...godeSettler) (any, error) {
	for _, p := range ps {
		select {
		case <-p.settled():
			return p.result()
		default:
		}
	}
	cases := make([]reflect.SelectCase, len(ps))
	for i, p := range ps {
		cases[i] = reflect.SelectCase{Dir: reflect.SelectRecv, Chan: reflect.ValueOf(p.settled())}
	}
	godeWait(ctx)
	i, _, _ := reflect.Select(cases)
	godeResume(ctx)
	return ps[i].result()
}

func godeRace0(ctx context.Context, ps ...godeSettler) error {
	_, err := godeRace(ctx, ps...)
	return err
}`}
}

// promiseElem is the Go type a promise of t holds: struct{} of one of no
// value.
func (g *gen) promiseElem(t *check.Type) string {
	if promiseVoid(t) {
		return "struct{}"
	}
	return g.goType(t)
}

func promiseVoid(t *check.Type) bool {
	return t == nil || t.Kind == check.KVoid || t.Kind == check.KLib && t.Lib == check.LibNever
}

// newPromise writes new Promise(executor).
func (g *gen) newPromise(e *syntax.NewExpr, elem *check.Type) string {
	g.helper("godePromise")
	exec := g.expr(e.Args[0])
	if promiseVoid(elem) {
		return fmt.Sprintf("godeNewPromise(func(godeResolve func(struct{}), godeReject func(error)) { (%s)(func() { godeResolve(struct{}{}) }, godeReject) })", exec)
	}
	return fmt.Sprintf("godeNewPromise[%s](%s)", g.goType(elem), exec)
}

// awaitPromise writes await p of a promise the program holds.
func (g *gen) awaitPromise(e *syntax.AwaitExpr) string {
	g.helper("godePromise")
	t := g.typeOf(e.X)
	p := g.expr(e.X)
	if promiseVoid(t.Elem) {
		return g.checkErr(fmt.Sprintf("godePromiseAwait0(%s, %s)", g.ctx(), p), &check.Func{Result: check.Void, Async: true})
	}
	return g.checkErr(fmt.Sprintf("godePromiseAwait(%s, %s)", g.ctx(), p), &check.Func{Result: t.Elem, Async: true})
}

// promiseRace writes await Promise.race([...]).
func (g *gen) promiseRace(pr *check.PromiseRaceInfo) string {
	g.helper("godePromise")
	ps := make([]string, len(pr.Elems))
	for i, el := range pr.Elems {
		p := g.temp()
		switch {
		case !pr.Calls[i]:
			g.line("%s := %s", p, g.expr(el))
		case promiseVoid(g.typeOf(el).Func.Result):
			g.line("%s := godeStartPromise0(%s, %s)", p, g.ctx(), g.expr(el))
		default:
			g.line("%s := godeStartPromise(%s, %s)", p, g.ctx(), g.expr(el))
		}
		ps[i] = p
	}
	list := strings.Join(ps, ", ")
	if promiseVoid(pr.Result) {
		return g.checkErr(fmt.Sprintf("godeRace0(%s, %s)", g.ctx(), list), &check.Func{Result: check.Void, Async: true})
	}
	v := g.checkErr(fmt.Sprintf("godeRace(%s, %s)", g.ctx(), list), &check.Func{Result: check.Unknown, Async: true})
	return fmt.Sprintf("%s.(%s)", v, g.goType(pr.Result))
}
