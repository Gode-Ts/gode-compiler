package compiler_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/compiler"
	"github.com/Gode-Ts/gode-compiler/internal/config"
)

// TestGonextTailwind: a gonext app's stylesheet of Tailwind CSS v4 is
// compiled as the app is built, for the class names of its files and of
// the sources its @source names; when gode builds a copy of the app, those
// are of the original's directory.
func TestGonextTailwind(t *testing.T) {
	ws := t.TempDir()
	write := func(name, content string) {
		p := filepath.Join(ws, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The stand-in for Tailwind's compiler of the tailwind package's tests.
	fake, _ := filepath.Abs("../tailwind/testdata/app/node_modules/tailwindcss")
	for _, f := range []string{"package.json", "index.css", "dist/lib.mjs"} {
		b, err := os.ReadFile(filepath.Join(fake, f))
		if err != nil {
			t.Fatal(err)
		}
		write(filepath.Join("node_modules/tailwindcss", f), string(b))
	}
	write("shared/card.tsx", `export const card = "grid";`+"\n")
	write("web/app/globals.css", "@import \"tailwindcss\";\n@source \"../../shared\";\n")
	write("web/app/layout.tsx", "import \"./globals.css\";\nimport type { ReactNode } from \"react\";\nexport default function RootLayout({ children }: { children: ReactNode }) {\n  return <html><body className=\"flex\">{children}</body></html>;\n}\n")
	write("web/app/page.tsx", "export default function Home() {\n  return <p>hola</p>;\n}\n")
	write("web/gode.json", `{"framework": "gonext", "entry": "."}`)
	// gode's copy of the app, as gode build makes it.
	copied := filepath.Join(ws, "web/.gode/work/1/src")
	for _, f := range []string{"app/globals.css", "app/layout.tsx", "app/page.tsx"} {
		b, _ := os.ReadFile(filepath.Join(ws, "web", f))
		write(filepath.Join("web/.gode/work/1/src", f), string(b))
	}
	cfg := config.Default().WithPackage("main").WithFramework("gonext")
	cfg.NPMRoot = filepath.Join(ws, "web")
	cfg.SourceOrigin, cfg.SourceCopy = filepath.Join(ws, "web"), copied
	result := compiler.CompileDir(copied, cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
	for _, want := range []string{`.from-tw{color:green}`, `.flex{--u: 1}`, `.grid{--u: 1}`} {
		if !strings.Contains(result.Go, want) {
			t.Errorf("the stylesheet has no %s", want)
		}
	}
	if strings.Contains(result.Go, `@import \"tailwindcss\"`) {
		t.Error("the stylesheet is served as written")
	}
}
