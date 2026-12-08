package compiler_test

import (
	"strings"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/compiler"
	"github.com/Gode-Ts/gode-compiler/internal/config"
)

func TestDependentAwaitsAreSequential(t *testing.T) {
	src := []byte(`
export type User = {
  id: string
}

export type Profile = {
  id: string
}

declare function fetchUser(id: string): Promise<User>
declare function fetchProfile(id: string): Promise<Profile>

export async function loadProfile(id: string): Promise<Profile> {
  const user = await fetchUser(id)
  const profile = await fetchProfile(user.id)
  return profile
}
`)

	result := compiler.CompileFile("input.ts", src, config.Default().WithPackage("api"))
	if result.Diagnostics.HasErrors() {
		t.Fatalf("unexpected diagnostics:\n%s", result.Diagnostics.String())
	}
	if strings.Contains(result.Go, "errgroup.WithContext") {
		t.Fatalf("dependent awaits must not be grouped in errgroup:\n%s", result.Go)
	}
	want := "user, err := FetchUser(ctx, id)\n\tif err != nil"
	if !strings.Contains(result.Go, want) {
		t.Fatalf("expected first await to be sequential with error handling, got:\n%s", result.Go)
	}
	want = "profile, err := FetchProfile(ctx, user.ID)\n\tif err != nil"
	if !strings.Contains(result.Go, want) {
		t.Fatalf("expected dependent await to run after user is available, got:\n%s", result.Go)
	}
}

func TestReturnAwaitLowersToErrorAwareReturn(t *testing.T) {
	src := []byte(`
export type User = {
  id: string
}

declare function fetchUser(id: string): Promise<User>

export async function loadUser(id: string): Promise<User> {
  return await fetchUser(id)
}
`)

	result := compiler.CompileFile("input.ts", src, config.Default().WithPackage("api"))
	if result.Diagnostics.HasErrors() {
		t.Fatalf("unexpected diagnostics:\n%s", result.Diagnostics.String())
	}
	if strings.Contains(result.Go, "return FetchUser(ctx, id), nil") {
		t.Fatalf("return await emitted invalid tuple return:\n%s", result.Go)
	}
	if !strings.Contains(result.Go, "return FetchUser(ctx, id)") {
		t.Fatalf("return await should delegate the async call directly, got:\n%s", result.Go)
	}
}

func TestNonAwaitedAsyncCallIsRejected(t *testing.T) {
	src := []byte(`
export type User = {
  id: string
}

declare function fetchUser(id: string): Promise<User>

export async function loadUser(id: string): Promise<User> {
  const pending = fetchUser(id)
  return pending
}
`)

	result := compiler.CompileFile("input.ts", src, config.Default().WithPackage("api"))
	if !result.Diagnostics.HasErrors() {
		t.Fatalf("expected diagnostics for non-awaited async call, got Go:\n%s", result.Go)
	}
	if !strings.Contains(result.Diagnostics.String(), `GODE_TYPE_002`) || !strings.Contains(result.Diagnostics.String(), `async call "fetchUser" must be awaited`) {
		t.Fatalf("unexpected diagnostics:\n%s", result.Diagnostics.String())
	}
}

func TestAwaitNonCallIsRejected(t *testing.T) {
	src := []byte(`
export async function loadValue(id: string): Promise<string> {
  const value: string = id
  return await value
}
`)

	result := compiler.CompileFile("input.ts", src, config.Default().WithPackage("api"))
	if !result.Diagnostics.HasErrors() {
		t.Fatalf("expected diagnostics for await on non-call, got Go:\n%s", result.Go)
	}
	if !strings.Contains(result.Diagnostics.String(), `GODE_TYPE_002`) || !strings.Contains(result.Diagnostics.String(), `await target must be a call returning Promise<T>`) {
		t.Fatalf("unexpected diagnostics:\n%s", result.Diagnostics.String())
	}
}

const asyncDecls = `
export type User = {
  id: string
}

declare function fetchUser(id: string): Promise<User>
declare function fetchOther(id: string): Promise<User>
declare function audit(id: string): Promise<string>
`

func TestIndependentAwaitsStaySequential(t *testing.T) {
	src := []byte(asyncDecls + `
export async function run(id: string): Promise<string> {
  const saved = await audit(id)
  const logged = await audit(id)
  return logged
}
`)
	result := compiler.CompileFile("input.ts", src, config.Default().WithPackage("api"))
	if result.Diagnostics.HasErrors() {
		t.Fatalf("unexpected diagnostics:\n%s", result.Diagnostics.String())
	}
	if strings.Contains(result.Go, "errgroup") {
		t.Fatalf("consecutive awaits must run in order, as in JavaScript:\n%s", result.Go)
	}
}

func TestPromiseAllGroupsDoNotShadowCallerContext(t *testing.T) {
	src := []byte(asyncDecls + `
export async function run(id: string): Promise<string> {
  const [a, b] = await Promise.all([fetchUser(id), fetchOther(id)])
  const [c, d] = await Promise.all([fetchUser(a.id), fetchOther(b.id)])
  const done = await audit(c.id)
  return done
}
`)
	result := compiler.CompileFile("input.ts", src, config.Default().WithPackage("api"))
	if result.Diagnostics.HasErrors() {
		t.Fatalf("unexpected diagnostics:\n%s", result.Diagnostics.String())
	}
	for _, want := range []string{
		"g, gctx := errgroup.WithContext(ctx)",
		"a, err = FetchUser(gctx, id)",
		"g2, gctx2 := errgroup.WithContext(ctx)",
		"c, err = FetchUser(gctx2, a.ID)",
		"done, err := Audit(ctx, c.ID)",
	} {
		if !strings.Contains(result.Go, want) {
			t.Fatalf("generated Go missing %q:\n%s", want, result.Go)
		}
	}
	if strings.Contains(result.Go, ", ctx := errgroup") {
		t.Fatalf("errgroup context must not shadow ctx:\n%s", result.Go)
	}
}

func TestPromiseAllRejectsInvalidShapes(t *testing.T) {
	for name, body := range map[string]string{
		"count mismatch": `const [a, b] = await Promise.all([fetchUser(id)])`,
		"sync element":   `const [a] = await Promise.all([id])`,
		"no promise all": `const [a, b] = await fetchUser(id)`,
	} {
		t.Run(name, func(t *testing.T) {
			src := []byte(asyncDecls + "\nexport async function run(id: string): Promise<string> {\n  " + body + "\n  return id\n}\n")
			result := compiler.CompileFile("input.ts", src, config.Default().WithPackage("api"))
			if !result.Diagnostics.HasErrors() {
				t.Fatalf("expected diagnostics, got Go:\n%s", result.Go)
			}
		})
	}
}
