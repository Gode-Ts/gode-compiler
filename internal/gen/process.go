package gen

// The runtime of process: Node's, of the Go process.
func init() {
	helperDefs["godeProcessSignals"] = helperDef{deps: []string{"godeMu"}, imports: []string{"os", "os/signal", "sync", "syscall"}, code: `
// godeProcessSignals are the signals process has listeners of: each is
// delivered on a goroutine of its own, which calls emit holding the
// module lock, as Node calls them from its loop; the process then does
// not end of it. With none left, the signal ends it again.
var godeProcessSignals = struct {
	sync.Mutex
	on map[string]chan os.Signal
}{on: map[string]chan os.Signal{}}

func godeProcessSignal(name string, on bool, emit func()) {
	var sig os.Signal
	switch name {
	case "SIGTERM":
		sig = syscall.SIGTERM
	case "SIGINT":
		sig = syscall.SIGINT
	case "SIGHUP":
		sig = syscall.SIGHUP
	case "SIGQUIT":
		sig = syscall.SIGQUIT
	default:
		return
	}
	godeProcessSignals.Lock()
	defer godeProcessSignals.Unlock()
	ch := godeProcessSignals.on[name]
	if !on {
		if ch != nil {
			signal.Stop(ch)
			close(ch)
			delete(godeProcessSignals.on, name)
		}
		return
	}
	if ch != nil {
		return
	}
	ch = make(chan os.Signal, 1)
	signal.Notify(ch, sig)
	godeProcessSignals.on[name] = ch
	go func() {
		for range ch {
			godeMu.Lock()
			emit()
			godeMu.Unlock()
		}
	}()
}
`}
	helperDefs["godeProcess"] = helperDef{imports: []string{"os", "runtime", "strconv", "time"}, code: `
var godeProcessStart = time.Now()

func godeProcessEnviron() []string { return os.Environ() }

func godeProcessArgv() []string {
	exe, err := os.Executable()
	if err != nil {
		exe = os.Args[0]
	}
	return append([]string{exe, exe}, os.Args[1:]...)
}

func godeProcessInfo(key string) string {
	switch key {
	case "platform":
		if runtime.GOOS == "windows" {
			return "win32"
		}
		return runtime.GOOS
	case "arch":
		switch runtime.GOARCH {
		case "amd64":
			return "x64"
		case "386":
			return "ia32"
		}
		return runtime.GOARCH
	case "version":
		return "v24.0.0"
	case "pid":
		return strconv.Itoa(os.Getpid())
	case "cwd":
		dir, _ := os.Getwd()
		return dir
	}
	return ""
}

func godeProcessExit(code float64) { os.Exit(int(code)) }

func godeProcessWrite(fd float64, chunk string) {
	if fd == 2 {
		os.Stderr.WriteString(chunk)
		return
	}
	os.Stdout.WriteString(chunk)
}

func godeProcessUptime() float64 { return time.Since(godeProcessStart).Seconds() }
`}
}
