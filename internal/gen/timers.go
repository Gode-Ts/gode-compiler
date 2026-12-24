package gen

func init() {
	helperDefs["godeTimers"] = helperDef{deps: []string{"godeMu", "godeHeld"}, imports: []string{"context", "fmt", "math", "os", "sync", "time"}, code: `
// godeTimers are the program's setTimeout and setInterval timers. Each
// calls its function on its own goroutine, holding the module lock, as
// JavaScript runs a timer's callback by itself; godeTimersWait waits for
// those still to fire, as Node keeps running until they have.
var godeTimers = struct {
	sync.Mutex
	next float64
	on   map[float64]*godeTimer
	wg   sync.WaitGroup
}{on: map[float64]*godeTimer{}}

type godeTimer struct {
	t       *time.Timer
	wait    time.Duration
	repeat  bool
	stopped bool
	// unref: the program does not wait for it (timeout.unref()).
	unref bool
}

func godeSetTimer(cb func(), ms *float64, repeat bool) float64 {
	frame := godeTimerFrame()
	return godeStartTimer(func() {
		godeMu.Lock()
		defer godeMu.Unlock()
		if godeAlsSwitch != nil {
			godeAlsSwitch(frame)
			defer godeAlsSwitch(nil)
		}
		cb()
	}, ms, repeat)
}

// godeTimerFrame is the context of the code that sets a timer, of the
// AsyncLocalStorage frame its callback runs in.
func godeTimerFrame() context.Context {
	if godeAlsKeep != nil {
		return godeAlsKeep(context.Background())
	}
	return context.Background()
}

// godeSetTimerAsync is godeSetTimer of an async function, which takes the
// lock as an async function does and lets go of it while it awaits. An
// error it rejects with ends the program, as Node's unhandled rejection.
func godeSetTimerAsync(cb func(context.Context) error, ms *float64, repeat bool) float64 {
	frame := godeTimerFrame()
	return godeStartTimer(func() {
		ctx, done := godeTake(frame, true)
		err := cb(ctx)
		done()
		if err != nil {
			fmt.Fprintln(os.Stderr, "Uncaught", err)
			os.Exit(1)
		}
	}, ms, repeat)
}

func godeStartTimer(run func(), ms *float64, repeat bool) float64 {
	d := 1.0
	if ms != nil && !math.IsNaN(*ms) && *ms >= 1 {
		d = math.Min(*ms, 2147483647)
	}
	wait := time.Duration(d * float64(time.Millisecond))
	godeTimers.Lock()
	defer godeTimers.Unlock()
	godeTimers.next++
	id := godeTimers.next
	tm := &godeTimer{repeat: repeat, wait: wait}
	godeTimers.on[id] = tm
	godeTimers.wg.Add(1)
	var fire func()
	fire = func() {
		godeTimers.Lock()
		if tm.stopped {
			godeTimers.Unlock()
			return
		}
		unref := tm.unref
		if !repeat {
			tm.stopped = true
			delete(godeTimers.on, id)
		}
		godeTimers.Unlock()
		run()
		if !repeat {
			if !unref {
				godeTimers.wg.Done()
			}
			return
		}
		godeTimers.Lock()
		if !tm.stopped {
			tm.t.Reset(wait)
		}
		godeTimers.Unlock()
	}
	tm.t = time.AfterFunc(wait, fire)
	return id
}

func godeClearTimer(id *float64) {
	if id == nil {
		return
	}
	godeTimers.Lock()
	defer godeTimers.Unlock()
	tm := godeTimers.on[*id]
	if tm == nil || tm.stopped {
		return
	}
	tm.stopped = true
	delete(godeTimers.on, *id)
	tm.t.Stop()
	if !tm.unref {
		godeTimers.wg.Done()
	}
}

// godeTimerUnref is timeout.unref(): the program ends without waiting for
// the timer, which still fires if it is running then.
func godeTimerUnref(id float64) float64 {
	godeTimers.Lock()
	defer godeTimers.Unlock()
	if tm := godeTimers.on[id]; tm != nil && !tm.stopped && !tm.unref {
		tm.unref = true
		godeTimers.wg.Done()
	}
	return id
}

// godeTimerRef is timeout.ref(): the program waits for it again.
func godeTimerRef(id float64) float64 {
	godeTimers.Lock()
	defer godeTimers.Unlock()
	if tm := godeTimers.on[id]; tm != nil && !tm.stopped && tm.unref {
		tm.unref = false
		godeTimers.wg.Add(1)
	}
	return id
}

// godeTimerHasRef is timeout.hasRef().
func godeTimerHasRef(id float64) bool {
	godeTimers.Lock()
	defer godeTimers.Unlock()
	tm := godeTimers.on[id]
	return tm != nil && !tm.unref
}

// godeTimerRefresh is timeout.refresh(): it fires its time from now.
func godeTimerRefresh(id float64) float64 {
	godeTimers.Lock()
	defer godeTimers.Unlock()
	if tm := godeTimers.on[id]; tm != nil && !tm.stopped {
		tm.t.Reset(tm.wait)
	}
	return id
}

// godeDetach starts f, an async function called and not awaited (void
// f()), as JavaScript does: at once, holding the lock of the code that
// calls it until it first waits or returns; then that code goes on, and f
// on its own, taking the lock again as an awaiting function does. Code
// that holds no lock of its own lets f take it. What f rejects with ends
// the program, as Node's unhandled rejection.
func godeDetach(ctx context.Context, f func(context.Context) error) {
	ctx = context.WithoutCancel(ctx)
	godeTimers.wg.Add(1)
	uncaught := func(err error) {
		if err != nil {
			fmt.Fprintln(os.Stderr, "Uncaught", err)
			os.Exit(1)
		}
	}
	// A read lock is not lent: f may write module state.
	parent := godeHeldOf(ctx)
	held := false
	if parent != nil {
		parent.mu.Lock()
		held = parent.locked && !parent.done && parent.write
		parent.mu.Unlock()
	}
	if !held {
		go func() {
			defer godeTimers.wg.Done()
			c, done := godeTake(ctx, true)
			err := f(c)
			done()
			uncaught(err)
		}()
		return
	}
	back := make(chan struct{})
	h := &godeHeld{write: true, locked: true, active: 1, handoff: back}
	go func() {
		defer godeTimers.wg.Done()
		err := f(context.WithValue(ctx, godeHeldKey{}, h))
		h.mu.Lock()
		if h.locked {
			h.release()
		}
		h.done = true
		h.mu.Unlock()
		uncaught(err)
	}()
	<-back
	if godeAlsSwitch != nil {
		// The caller goes on with its own frame.
		godeAlsSwitch(ctx)
	}
}

func godeTimersWait() {
	godeTimers.wg.Wait()
}`}
}
