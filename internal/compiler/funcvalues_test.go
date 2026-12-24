package compiler_test

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// TestFunctionValueReadsLaterFiles: a module variable of one file holds a
// function of a second ({ mark }) whose body reads a variable of its own
// file and one of a third, checked after the first: the variables are
// checked before the body.
func TestFunctionValueReadsLaterFiles(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	result := compileFiles(t, map[string]string{
		"a_index.ts": `import { mark } from "./b_mark"
export const tools = { mark }
`,
		"b_mark.ts": `import { key } from "./c_keys"
const one = Number("1")
export function mark(target: new (...args: any[]) => unknown): void {
  Object.defineProperty(target, key, { value: one })
}
`,
		"c_keys.ts": `export const key = Symbol.for("k")
`,
		"main.ts": `import { tools } from "./a_index"
import { key } from "./c_keys"
class A {}
export function main(): void {
  tools.mark(A)
  console.log(typeof tools.mark, (A as unknown as Record<symbol, unknown>)[key])
}
`,
	})
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	// node: function 1
	if got := string(buildAndRun(t, t.TempDir(), result)); got != "function 1\n" {
		t.Errorf("output = %q, want %q", got, "function 1\n")
	}
}

// TestWebAPIOutsideGonext: a program that is not a Next.js app makes and
// reads Responses, a Request and URLs, with the Web API of gode's Next.js
// library; main.out is Node's output.
func TestWebAPIOutsideGonext(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	// webfiles: Blob, File and FormData's values of either; webstrings:
	// string | File and objects with a toString() written in strings;
	// webstreams: TextEncoder, TextDecoder and streams; webheaders:
	// Object.fromEntries(headers); webjson: request.json().catch(...) as T;
	// webearly: URL methods in a function a type reads first; webspread: a
	// spread whose property a later key replaces; webbytes: bytes[i] of
	// a Uint8Array.
	for _, dir := range []string{"webapi", "webfiles", "webstrings", "webtypeof", "webabort", "webempty", "webstreams", "webheaders", "webjson", "webearly", "webspread", "webbytes", "webcrypto", "webcryptoedges"} {
		t.Run(dir, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join("testdata", dir, "main.ts"))
			if err != nil {
				t.Fatal(err)
			}
			want, _ := os.ReadFile(filepath.Join("testdata", dir, "main.out"))
			result := compileFiles(t, map[string]string{"main.ts": string(src)})
			if result.Diagnostics.HasErrors() {
				t.Fatal(result.Diagnostics.String())
			}
			if strings.Contains(result.Go, "gonext") && strings.Contains(result.Go, "github.com/Gode-Ts/gonext") {
				t.Error("the program imports gonext: it is not a Next.js app")
			}
			if got := buildAndRun(t, t.TempDir(), result); !bytes.Equal(got, want) {
				t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
			}
		})
	}
}

// TestDefaultReadsVariableOfItsFile: a module variable calls a function of
// a file checked after its own, whose parameter's default reads a variable
// of that file: the variable is declared first. The output is Node's.
func TestDefaultReadsVariableOfItsFile(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	result := compileFiles(t, map[string]string{
		"main.ts": `import { messageOf } from "./zerrors"

const first = messageOf(42)
const second = messageOf(new Error("disk full"))

export async function main(): Promise<void> {
  console.log(first, "|", second, "|", messageOf(null, "fallback"))
}
`,
		"zerrors.ts": `export const DEFAULT_MESSAGE = "Unexpected error"

export function messageOf(cause: unknown, fallbackMessage = DEFAULT_MESSAGE) {
  return cause instanceof Error && cause.message.length > 0 ? cause.message : fallbackMessage
}
`,
	})
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	want := "Unexpected error | disk full | fallback\n"
	if got := string(buildAndRun(t, t.TempDir(), result)); got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}

// TestStaticReadFirst: a function of a file whose result type another
// file reads first calls a static method of a class declared after it,
// which reads a static field: both are declared when read. The output is
// Node's.
func TestStaticReadFirst(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	result := compileFiles(t, map[string]string{
		"main.ts": `// A function of another file whose result type is read first, through
// ReturnType, calls a static method of a class declared after it there.
import { createEnvelope, type Envelope } from "./envelope"

type Created = ReturnType<typeof createEnvelope>

const first: Created = createEnvelope({ id: "e0" })

export function main(): void {
  const e: Envelope = createEnvelope({ id: "e1" })
  console.log(first.id, e.id, e.kind)
}
`,
		"envelope.ts": `export interface EnvelopeInput {
  readonly id: string
}

export interface Envelope {
  readonly id: string
  readonly kind: string
}

export function createEnvelope(input: EnvelopeInput) {
  return EnvelopeFactory.create(input)
}

export class EnvelopeFactory {
  static readonly instance = new EnvelopeFactory()

  static create(input: EnvelopeInput) {
    return EnvelopeFactory.instance.create(input)
  }

  create(input: EnvelopeInput): Envelope {
    return { id: input.id, kind: "integration" }
  }
}
`,
	})
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	want := "e0 e1 integration\n"
	if got := string(buildAndRun(t, t.TempDir(), result)); got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}

// TestAsyncLocalStorage: node:async_hooks' AsyncLocalStorage, whose
// TypeScript the compiler adds: asynclocalrun, run nested and in
// Promise.all, read by a function that is not async; asynclocalchains,
// chains that interleave and a timer set in run. The output is Node's.
func TestAsyncLocalStorage(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	for _, dir := range []string{"asynclocalrun", "asynclocalchains", "processlisteners"} {
		t.Run(dir, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join("testdata", dir, "main.ts"))
			if err != nil {
				t.Fatal(err)
			}
			want, _ := os.ReadFile(filepath.Join("testdata", dir, "main.out"))
			result := compileFiles(t, map[string]string{"main.ts": string(src)})
			if result.Diagnostics.HasErrors() {
				t.Fatal(result.Diagnostics.String())
			}
			if got := buildAndRun(t, t.TempDir(), result); !bytes.Equal(got, want) {
				t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
			}
		})
	}
}

// TestNodeURL: node:url's pathToFileURL and fileURLToPath, and
// import.meta, whose TypeScript the compiler adds. The output is Node's.
func TestNodeURL(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	files := map[string]string{}
	for _, name := range []string{"main.ts", "other.ts"} {
		src, err := os.ReadFile(filepath.Join("testdata", "nodeurl", name))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = string(src)
	}
	want, _ := os.ReadFile(filepath.Join("testdata", "nodeurl", "main.out"))
	result := compileFiles(t, files)
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	if got := buildAndRun(t, t.TempDir(), result); !bytes.Equal(got, want) {
		t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
	}
}

// TestGenericClassOfLaterError: a class extends an instance of a generic
// class that extends a class of a file read after it, which extends
// Error. The output is Node's.
func TestGenericClassOfLaterError(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	files := map[string]string{}
	for _, name := range []string{"main.ts", "holder.ts", "zbase.ts"} {
		src, err := os.ReadFile(filepath.Join("testdata", "genericerrorbase", name))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = string(src)
	}
	want, _ := os.ReadFile(filepath.Join("testdata", "genericerrorbase", "main.out"))
	result := compileFiles(t, files)
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	if got := buildAndRun(t, t.TempDir(), result); !bytes.Equal(got, want) {
		t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
	}
}

// TestOnDemandDeclarations: a class's field typed ReturnType<typeof
// createInbox<Sql>> infers createInbox's result from its body before the
// module's declarations, and the body reads consts of its module and
// passes a function of another file as a value: they are declared when it
// reads them. The output is Node's.
func TestOnDemandDeclarations(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	files := map[string]string{}
	for _, name := range []string{"main.ts", "adapter.ts", "errors.ts", "inbox.ts"} {
		src, err := os.ReadFile(filepath.Join("testdata", "ondemanddecls", name))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = string(src)
	}
	want, _ := os.ReadFile(filepath.Join("testdata", "ondemanddecls", "main.out"))
	result := compileFiles(t, files)
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	if got := buildAndRun(t, t.TempDir(), result); !bytes.Equal(got, want) {
		t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
	}
}

// TestProcessSignal: a listener of process.once("SIGTERM") is called when
// the process gets the signal, which then does not end it, as in Node.
func TestProcessSignal(t *testing.T) {
	if testing.Short() || runtime.GOOS == "windows" {
		t.Skip("builds a Go program and signals it")
	}
	result := compileFiles(t, map[string]string{"main.ts": `export async function main(): Promise<void> {
  let stop = false
  process.once("SIGTERM", (...args: unknown[]) => {
    console.log("got", String(args[0]))
    stop = true
  })
  console.log("ready")
  for (let i = 0; i < 200 && !stop; i++) {
    await new Promise((resolve) => setTimeout(resolve, 25))
  }
  console.log(stop ? "stopped" : "timeout", process.listenerCount("SIGTERM"))
}
`})
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	cmd := exec.Command(buildProgram(t, t.TempDir(), result))
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewReader(out)
	if first, _ := lines.ReadString('\n'); first != "ready\n" {
		t.Fatalf("first line %q", first)
	}
	cmd.Process.Signal(syscall.SIGTERM)
	rest, _ := io.ReadAll(lines)
	if err := cmd.Wait(); err != nil {
		t.Fatalf("the program ended of the signal: %v\n%s", err, rest)
	}
	if got := string(rest); got != "got SIGTERM\nstopped 0\n" {
		t.Errorf("output %q", got)
	}
}

// TestProgramExit: a program of no main, as a job, whose module starts
// its work and sets process.exitCode: GodeProgramExit waits for the timers
// and the async work it left, and gives the code, as Node exits with.
func TestProgramExit(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	result := compileFiles(t, map[string]string{"main.ts": `async function work(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, 30))
  console.log("work done")
  process.exitCode = 3
}

function start(): void {
  console.log("module ran")
  void work()
  setTimeout(() => console.log("timer fired"), 60)
}

start()
`})
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	bin := buildProgramMain(t, t.TempDir(), result, "package main\n\nimport \"os\"\n\nfunc main() { os.Exit(GodeProgramExit()) }\n")
	out, err := exec.Command(bin).CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Fatalf("exit: %v\n%s", err, out)
	}
	if got := string(out); got != "module ran\nwork done\ntimer fired\n" {
		t.Errorf("output %q", got)
	}
}
