package gen

func init() {
	helperDefs["godeTimers"] = helperDef{deps: []string{"godeMu"}, imports: []string{"context", "fmt", "math", "os", "sync", "time"}, code: `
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
	repeat  bool
	stopped bool
}

func godeSetTimer(cb func(), ms *float64, repeat bool) float64 {
	return godeStartTimer(func() {
		godeMu.Lock()
		defer godeMu.Unlock()
		cb()
	}, ms, repeat)
}

// godeSetTimerAsync is godeSetTimer of an async function, which takes the
// lock as an async function does and lets go of it while it awaits. An
// error it rejects with ends the program, as Node's unhandled rejection.
func godeSetTimerAsync(cb func(context.Context) error, ms *float64, repeat bool) float64 {
	return godeStartTimer(func() {
		ctx, done := godeTake(context.Background(), true)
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
	tm := &godeTimer{repeat: repeat}
	godeTimers.on[id] = tm
	godeTimers.wg.Add(1)
	var fire func()
	fire = func() {
		godeTimers.Lock()
		if tm.stopped {
			godeTimers.Unlock()
			return
		}
		if !repeat {
			tm.stopped = true
			delete(godeTimers.on, id)
		}
		godeTimers.Unlock()
		run()
		if !repeat {
			godeTimers.wg.Done()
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
	godeTimers.wg.Done()
}

func godeTimersWait() {
	godeTimers.wg.Wait()
}`}
}
