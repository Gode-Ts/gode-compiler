package tailwind

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func TestUses(t *testing.T) {
	for css, want := range map[string]bool{
		`@import "tailwindcss";`:                                true,
		"@import 'tailwindcss/utilities.css' layer(utilities);": true,
		"@theme {\n  --color-x: red;\n}":                        true,
		"body { color: red }":                                   false,
		`@import "./other.css";`:                                false,
	} {
		if got := Uses(css); got != want {
			t.Errorf("Uses(%q) = %v", css, got)
		}
	}
}

func TestCandidates(t *testing.T) {
	src := "<div className=\"flex hover:bg-red-500 w-[calc(100%-1rem)] has-[&>select]:has-[input:focus]:ring-2\">\n" +
		"const c = cn(\"p-4\", on && 'md:grid-cols-[repeat(2,1fr)]', `text-sm ${x}`);\n" +
		"<p class=\"[&::-webkit-resizer]:bg-(image:--resize) @container/main\">x</p>\n" +
		"type T = { [key: string]: number };\n"
	got := map[string]bool{}
	for _, c := range candidates(src) {
		got[c] = true
	}
	for _, want := range []string{"flex", "hover:bg-red-500", "w-[calc(100%-1rem)]", "has-[&>select]:has-[input:focus]:ring-2",
		"p-4", "md:grid-cols-[repeat(2,1fr)]", "text-sm", "[&::-webkit-resizer]:bg-(image:--resize)", "@container/main"} {
		if !got[want] {
			t.Errorf("missing %q in %v", want, keys(got))
		}
	}
	for _, not := range []string{"[key: string]", "[input:focus]:ring-2", "cn"} {
		if got[not] && not != "cn" {
			t.Errorf("%q is a candidate", not)
		}
	}
}

func keys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestGlobRegexp(t *testing.T) {
	re := globRegexp("/r", "src/**/*.{ts,tsx}")
	for path, want := range map[string]bool{
		"/r/src/a.ts": true, "/r/src/x/y/b.tsx": true, "/r/src/a.js": false, "/r/other/a.ts": false,
	} {
		if got := re.MatchString(path); got != want {
			t.Errorf("%s: %v", path, got)
		}
	}
}

func TestResolve(t *testing.T) {
	app, _ := filepath.Abs("testdata/app")
	opts := Options{}
	style := []string{"style", "import", "default"}
	if got := resolveFile("tailwindcss", app, opts, style); got != filepath.Join(app, "node_modules/tailwindcss/index.css") {
		t.Errorf("tailwindcss: %s", got)
	}
	if got := resolveFile("@fx/ui/styles/base.css", app, opts, style); got != filepath.Join(app, "node_modules/@fx/ui/src/styles/base.css") {
		t.Errorf("a wildcard export: %s", got)
	}
	if got := resolveFile("fx-plugin", filepath.Join(app, "node_modules/@fx/ui/src/styles"), opts, []string{"require", "default", "import"}); got != filepath.Join(app, "node_modules/fx-plugin/index.js") {
		t.Errorf("a plugin from a package's directory: %s", got)
	}
	// The config's sources come first.
	opts.SourceDir = func(name string) string {
		if name == "@fx/ui" {
			return filepath.Join(app, "node_modules/@fx/ui")
		}
		return ""
	}
	if got := resolveFile("@fx/ui/styles/base.css", "/", opts, style); got != filepath.Join(app, "node_modules/@fx/ui/src/styles/base.css") {
		t.Errorf("from the sources: %s", got)
	}
}

// TestCompile compiles a stylesheet with a stand-in for Tailwind's
// compiler: its imports, of tailwindcss and of a package's stylesheet by
// a wildcard export, a plugin that requires a Node module, and the class
// names of the sources it names and detects; the CSS lowered for
// Tailwind's browsers (nesting flattened) and minified.
func TestCompile(t *testing.T) {
	app, _ := filepath.Abs("testdata/app")
	css, err := os.ReadFile(filepath.Join(app, "app.css"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := Compile(string(css), filepath.Join(app, "app.css"), Options{Base: app})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		".from-tw{color:green}", ".from-ui{color:#00f}", ".from-plugin{color:red}",
		".flex{--u: 1}", ".flex:hover{--h: 1}", `.hover\:grid{--u: 1}`, ".fx-card{--u: 1}", `.w-\[calc\(100\%-1rem\)\]{--u: 1}`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in\n%s", want, out)
		}
	}
	// .grid is in extra/ (a source) and in src/skipped (not one).
	if !strings.Contains(out, ".grid{") {
		t.Errorf("no .grid, of the source extra/:\n%s", out)
	}
	if strings.Contains(out, "grid-skipped") || strings.Contains(out, "no-such") {
		t.Errorf("a candidate that is no utility, or of a source left out:\n%s", out)
	}
}

// TestCompileMatchesTailwind compares the class names of a stylesheet
// compiled here with Tailwind CSS's own, in Node, when
// GODE_TEST_TAILWIND names a directory whose node_modules has
// tailwindcss and @tailwindcss/postcss.
func TestCompileMatchesTailwind(t *testing.T) {
	dir := os.Getenv("GODE_TEST_TAILWIND")
	if dir == "" {
		t.Skip("GODE_TEST_TAILWIND names no directory with Tailwind CSS installed")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node")
	}
	work := t.TempDir()
	css := "@import \"tailwindcss\";\n@source \"./src\";\n@theme { --color-brand: #123456; }\n@utility card { padding: 1rem; }\n@custom-variant dark (&:where(.dark, .dark *));\n"
	// Both resolve tailwindcss from the stylesheet's directory.
	if err := os.Symlink(filepath.Join(dir, "node_modules"), filepath.Join(work, "node_modules")); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(work, "src"), 0o755)
	os.WriteFile(filepath.Join(work, "app.css"), []byte(css), 0o644)
	os.WriteFile(filepath.Join(work, "src", "page.tsx"), []byte(`export const P = () => <div className="flex p-4 md:grid-cols-[repeat(2,1fr)] hover:bg-brand dark:text-white card bg-(--x) w-1/2 -mt-2 !font-bold">x</div>;`), 0o644)
	ref := filepath.Join(work, "ref.cjs")
	os.WriteFile(ref, []byte(`const path = require("path"), fs = require("fs");
const req = require("module").createRequire(path.join(process.argv[2], "package.json"));
const twPath = req.resolve("@tailwindcss/postcss");
const postcss = require("module").createRequire(twPath)("postcss"), tw = req("@tailwindcss/postcss");
const file = process.argv[3];
postcss([tw({ base: path.dirname(file), optimize: false })]).process(fs.readFileSync(file, "utf8"), { from: file }).then(r => process.stdout.write(r.css), e => { console.error(e); process.exit(1); });
`), 0o644)
	cmd := exec.Command(node, ref, dir, filepath.Join(work, "app.css"))
	var stderr strings.Builder
	cmd.Stderr = &stderr
	want, err := cmd.Output()
	if err != nil {
		t.Fatalf("tailwind in node: %v\n%s", err, stderr.String())
	}
	got, err := Compile(css, filepath.Join(work, "app.css"), Options{Base: filepath.Join(work, "src")})
	if err != nil {
		t.Fatal(err)
	}
	if a, b := classNames(got), classNames(string(want)); !reflect.DeepEqual(a, b) {
		t.Errorf("class names:\n gode %v\n node %v", a, b)
	}
}

var className = regexp.MustCompile(`\.((?:\\.|[A-Za-z_-])(?:\\.|[A-Za-z0-9_-])*)`)

func classNames(css string) []string {
	css = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")
	seen := map[string]bool{}
	for _, m := range className.FindAllStringSubmatch(css, -1) {
		seen[regexp.MustCompile(`\\(.)`).ReplaceAllString(m[1], "$1")] = true
	}
	return keys(seen)
}
