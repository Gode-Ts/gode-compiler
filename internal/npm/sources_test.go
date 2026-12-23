package npm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeFiles writes files under root, by their paths.
func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, contents := range files {
		name = filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestClientBundlesFromSources: a package the config gives sources for is
// bundled from them, whichever copy node_modules links where it is
// imported (pnpm makes one for each set of peers), so that the client
// components share one module: one React context.
func TestClientBundlesFromSources(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"node_modules/react/index.js":              "export function createElement(){ return null }",
		"node_modules/react-dom/server.browser.js": "export function renderToString(){ return '' }",
		"node_modules/react-dom/client.js":         "export function hydrateRoot(){ return {} }",
		// The copies node_modules links, of a module a component and a
		// package's component import.
		"node_modules/@fx/ctx/package.json":     `{"name":"@fx/ctx","exports":{".":"./index.js","./hook":"./hook.js"}}`,
		"node_modules/@fx/ctx/index.js":         "export const ctx = 'COPY-ROOT';",
		"node_modules/@fx/ctx/hook.js":          "export const hook = 'HOOK-ROOT';",
		"mod/node_modules/@fx/ctx/package.json": `{"name":"@fx/ctx","exports":{".":"./index.js"}}`,
		"mod/node_modules/@fx/ctx/index.js":     "export const ctx = 'COPY-MOD';",
		"src/ctx/package.json":                  `{"name":"@fx/ctx","exports":{".":{"types":"./src/index.ts","import":"./src/index.ts"},"./hook":"./src/hook.ts"}}`,
		"src/ctx/src/index.ts":                  "export const ctx: string = 'SOURCES';",
		"src/ctx/src/hook.ts":                   "export const hook: string = 'HOOK-SOURCES';",
		"app/Card.js":                           "import { ctx } from '@fx/ctx'; import { hook } from '@fx/ctx/hook'; export default function Card(){ return ctx + hook }",
		"mod/Badge.js":                          "import { ctx } from '@fx/ctx'; export function Badge(){ return ctx }",
	})
	comps := []Component{{File: filepath.Join(root, "app/Card.js"), Export: "default"}, {File: filepath.Join(root, "mod/Badge.js"), Export: "Badge"}}
	sourceDir := func(name string) string {
		if name == "@fx/ctx" {
			return filepath.Join(root, "src/ctx")
		}
		return ""
	}
	ssr, browser, err := ClientBundlesWith(comps, nil, root, ClientOptions{SourceDir: sourceDir})
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{"ssr": ssr, "browser": browser} {
		js := string(b)
		for _, copy := range []string{"COPY-ROOT", "COPY-MOD", "HOOK-ROOT"} {
			if strings.Contains(js, copy) {
				t.Errorf("the %s bundle has the copy %s", name, copy)
			}
		}
		if strings.Count(js, `"SOURCES"`) != 1 || strings.Count(js, `"HOOK-SOURCES"`) != 1 {
			t.Errorf("the %s bundle has not the sources once each", name)
		}
	}
	// Without sources: each copy, as node_modules links them.
	ssr, _, err = ClientBundles(comps, nil, root)
	if err != nil {
		t.Fatal(err)
	}
	if js := string(ssr); !strings.Contains(js, "COPY-ROOT") || !strings.Contains(js, "COPY-MOD") {
		t.Error("without sources, the copies are not bundled")
	}
}

// TestClientProcessEnv: client components read process.env as Next.js
// gives it to the browser: NEXT_PUBLIC_ variables, as the build's
// environment has them, and nothing else.
func TestClientProcessEnv(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"node_modules/react/index.js":              "export function createElement(){ return null }",
		"node_modules/react-dom/server.browser.js": "export function renderToString(){ return '' }",
		"node_modules/react-dom/client.js":         "export function hydrateRoot(){ return {} }",
		"Env.js":                                   "export default function Env(){ return [process.env.NEXT_PUBLIC_GODE_TEST_URL, process.env.GODE_TEST_SECRET, Object.keys(process.env).length, process.env.NODE_ENV].join('|') }",
	})
	t.Setenv("NEXT_PUBLIC_GODE_TEST_URL", "https://example.test/")
	t.Setenv("GODE_TEST_SECRET", "do-not-ship")
	_, browser, err := ClientBundles([]Component{{File: filepath.Join(root, "Env.js"), Export: "default"}}, nil, root)
	if err != nil {
		t.Fatal(err)
	}
	js := string(browser)
	if !strings.Contains(js, `"https://example.test/"`) {
		t.Error("NEXT_PUBLIC_GODE_TEST_URL is not inlined")
	}
	if strings.Contains(js, "do-not-ship") || strings.Contains(js, "process.env") {
		t.Errorf("the bundle reads process.env or has a variable that is not public:\n%s", js[strings.Index(js, "function Env")-0:][:300])
	}
}
