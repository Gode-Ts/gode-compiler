package gen

// The runtime of process: Node's, of the Go process.
func init() {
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

func godeProcessUptime() float64 { return time.Since(godeProcessStart).Seconds() }
`}
}
