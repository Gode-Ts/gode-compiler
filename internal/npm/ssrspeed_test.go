package npm

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/dop251/goja"
)

// reactRenderToString is React 19's renderToString as esbuild writes it
// minified, with a stand-in startFlowing that writes chunks and a null.
const reactRenderToString = `function startFlowing(request,destination){destination.push("<p>");destination.push(null);destination.push("hola");destination.push("</p>")}
function renderToStringImpl(children,options){var readyToStream=!1,result="",didFatal=!1,fatalError2=null,abortReason={};readyToStream=!0;startFlowing(children,{push:function(chunk){return chunk!==null&&(result+=chunk),!0},destroy:function(error){didFatal=!0,fatalError2=error}}),didFatal&&fatalError2!==abortReason;if(!readyToStream)throw Error("426");return result}exports.renderToString=renderToStringImpl;`

// TestJoinedRenderToString: React's renderToString keeps its chunks in an
// array it joins, giving the same HTML; a renderToString of another
// shape is left as it is.
func TestJoinedRenderToString(t *testing.T) {
	joined := string(joinedRenderToString([]byte(reactRenderToString)))
	if joined == reactRenderToString || !strings.Contains(joined, "result.push(chunk)") || !strings.Contains(joined, `return result.join("")}`) {
		t.Fatalf("not joined:\n%s", joined)
	}
	run := func(src string) string {
		vm := goja.New()
		if _, err := vm.RunString("var exports = {};" + src); err != nil {
			t.Fatal(err)
		}
		v, err := vm.RunString(`exports.renderToString({})`)
		if err != nil {
			t.Fatal(err)
		}
		return v.String()
	}
	if got, want := run(joined), run(reactRenderToString); got != want || got != "<p>hola</p>" {
		t.Errorf("joined %q, as written %q", got, want)
	}
	other := strings.Replace(reactRenderToString, "(result+=chunk)", "(result+=String(chunk))", 1)
	if got := string(joinedRenderToString([]byte(other))); got != other {
		t.Errorf("another renderToString was changed:\n%s", got)
	}
}

// TestSSRObjectSpread: the bundle the server renders client components
// with spreads and rests objects itself, as goja does, not through the
// functions esbuild writes for ES2017.
func TestSSRObjectSpread(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"node_modules/react/index.js":              "export function createElement(t, p){ return t(p) }",
		"node_modules/react-dom/server.browser.js": "export function renderToString(s){ return s }",
		"node_modules/react-dom/client.js":         "export function hydrateRoot(){ return {} }",
		"Spread.js":                                "export default function Spread(props){ const { a, ...rest } = props; const all = { ...rest, a }; return Object.keys(all).join(',') }",
	})
	ssr, _, err := ClientBundles([]Component{{File: filepath.Join(root, "Spread.js"), Export: "default"}}, nil, root)
	if err != nil {
		t.Fatal(err)
	}
	js := string(ssr)
	for _, helper := range []string{"__spreadValues", "__objRest"} {
		if strings.Contains(js, helper) {
			t.Errorf("the bundle spreads through %s", helper)
		}
	}
	if !strings.Contains(js, "...rest") {
		t.Errorf("no object spread in the bundle:\n%s", js[strings.Index(js, "function Spread"):][:200])
	}
}
