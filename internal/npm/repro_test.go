package npm

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestBundlesIgnoreBuildDirectory(t *testing.T) {
	build := func(root, workID string) (ssr, browser, server []byte) {
		t.Helper()
		write := func(name, contents string) {
			t.Helper()
			name = filepath.Join(root, name)
			if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(name, []byte(contents), 0644); err != nil {
				t.Fatal(err)
			}
		}
		write("node_modules/react/index.js", "export function createElement(){ return null }")
		write("node_modules/react-dom/server.browser.js", "export function renderToString(){ return '' }")
		write("node_modules/react-dom/client.js", "export function hydrateRoot(){ return {} }")
		write("node_modules/contract/index.js", "export function message(){ return 'inbox' }")
		source := filepath.Join(".gode/work", workID, "src/Card.js")
		write(source, "export default function Card(){ return 'task' }")
		ssr, browser, err := ClientBundles([]Component{{File: filepath.Join(root, source), Export: "default"}}, nil, root)
		if err != nil {
			t.Fatal(err)
		}
		server, err = Bundle([]string{"contract"}, root, "testGlobal")
		if err != nil {
			t.Fatal(err)
		}
		return ssr, browser, server
	}
	dir := t.TempDir()
	a, b, c := build(filepath.Join(dir, "install-a"), "build-one")
	x, y, z := build(filepath.Join(dir, "install-b"), "build-two")
	for _, tc := range []struct {
		name string
		a, b []byte
	}{{"SSR", a, x}, {"browser", b, y}, {"npm server", c, z}} {
		if !bytes.Equal(tc.a, tc.b) {
			t.Errorf("%s changes between identical clean inputs", tc.name)
		}
	}
}
