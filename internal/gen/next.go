package gen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// GonextPkg is the runtime of Next.js apps.
const GonextPkg = "github.com/Gode-Ts/gonext"

// nextCall writes a call of the gonext runtime: the request the program
// reads by its handle.
func (g *gen) nextCall(e *syntax.CallExpr, name string) string {
	if name == "__gonextFetch" {
		// A request, in an app as in any program.
		g.helper("godeFetch")
		args := g.seq(len(e.Args), func(i int) string { return g.expr(e.Args[i]) })
		call := fmt.Sprintf("godeFetch(%s, %s)", g.fn.ctx, strings.Join(args, ", "))
		return g.checkErr(call, &check.Func{Result: check.ArrayOf(check.String), Throws: true})
	}
	if bytesIntrinsics[name] {
		// Bytes, in an app as in any program.
		g.helper("godeBytes")
		args := g.seq(len(e.Args), func(i int) string { return g.expr(e.Args[i]) })
		return "godeBytes" + strings.TrimPrefix(name, "__gonext") + "(" + strings.Join(args, ", ") + ")"
	}
	if cryptoIntrinsics[name] {
		// Web Crypto and base64, in an app as in any program.
		g.helper("godeCrypto")
		if name == "__gonextRandomUUID" {
			g.helper("godeRandomUUID")
			return "godeRandomUUID()"
		}
		args := g.seq(len(e.Args), func(i int) string { return g.expr(e.Args[i]) })
		return "godeCrypto" + strings.TrimPrefix(name, "__gonext") + "(" + strings.Join(args, ", ") + ")"
	}
	if g.localWeb {
		return g.localWebCall(e, name)
	}
	g.use(GonextPkg)
	if name == "__gonextStream" {
		// The cancel of a stream runs once the route has returned, when the
		// client goes away: holding the lock, as a timer's callback does.
		g.helper("godeMu")
		args := g.seq(len(e.Args), func(i int) string { return g.expr(e.Args[i]) })
		cancel := fmt.Sprintf("func() {\ngodeMu.Lock()\ndefer godeMu.Unlock()\n(%s)()\n}", args[3])
		return fmt.Sprintf("gonext.Stream(%s, %s, %s, %s)", args[0], args[1], args[2], cancel)
	}
	if name == "__gonextSuspense" {
		if arrow, ok := e.Args[2].(*syntax.ArrowFunc); ok {
			g.capturesCtx[arrow] = true
		}
	}
	args := g.seq(len(e.Args), func(i int) string { return g.expr(e.Args[i]) })
	fn := strings.TrimPrefix(name, "__gonext")
	switch name {
	case "__gonextCtxHandle":
		return "gonext.HandleOf(" + g.fn.ctx + ")"
	case "__gonextActionRef":
		return g.actionRef(e)
	case "__gonextURL":
		fn = "URLPart"
	case "__gonextSuspense":
		// The boundary's content renders after the function around it has
		// returned, so without its lock: it takes the lock it needs.
		if arrow, ok := e.Args[2].(*syntax.ArrowFunc); ok {
			g.helper("godeHeld")
			ctx := g.fn.ctx
			parent := ctx
			if g.slotLoading {
				parent = "gonext.SuspenseContext(" + ctx + ")"
			}
			// Not the lock of the function around it, which has returned.
			lock := ctx + " := godeFree(" + parent + ")\n_ = " + ctx + "\n"
			if info := g.info.Arrows[arrow]; info != nil && (info.UsesModuleState || info.ReadsState) {
				lock = fmt.Sprintf("%s, godeDone := godeTake(%s, %t)\ndefer godeDone()\n", ctx, parent, info.UsesModuleState)
			}
			i := strings.Index(args[2], "{\n")
			args[2] = args[2][:i+2] + lock + args[2][i+2:]
		}
		if len(g.info.NPMModules) > 0 {
			// It renders in a goroutine of its own, which keeps to the
			// JavaScript runtime of the code around it, as a branch.
			g.helper("godeJS")
			i := strings.Index(args[2], "{\n")
			sig := strings.TrimSpace(args[2][:i])
			args[2] = "func(godeJSp int64) " + sig + " {\nreturn " + args[2][:i+2] + "defer godeJSBranch(godeJSp)()\n" + args[2][i+2:] + "\n}(godeJSParent())"
		}
	case "__gonextProps", "__gonextArg":
		// JSON read as the type expected of it.
		g.helper("godeJSONParse")
		t := g.typeOf(e)
		return g.checkErr("godeJSONParse["+g.goType(t)+"](gonext."+fn+"("+strings.Join(args, ", ")+"))", &check.Func{Result: t, Throws: true})
	}
	return "gonext." + fn + "(" + strings.Join(args, ", ") + ")"
}

// GonextRoute is a file of a Next.js app, as the compiler registers it
// with the runtime.
type GonextRoute struct {
	// Kind is layout, loading, page, notfound, route, middleware or css.
	Kind string
	// Path is the route, as /tasks/[id]; for a layout, its id.
	Path string
	// Method is the HTTP method of a route handler.
	Method string
	// Layouts are a page or slot branch's layout and loading ids, outermost first.
	Layouts []string
	// Func and Meta name the TypeScript functions that render it and
	// read its metadata; Meta may be empty.
	Func, Meta string
	// CSS is the stylesheet's content, for css.
	CSS string
	// Matchers are a middleware's config.matcher.
	Matchers []string
	// Layout and Name are, for a slot or an intercepting route, the
	// layout (its id) and the parallel route it fills; Names are the
	// parallel routes of a layout, for slots.
	Layout, Name string
	Names        []string
}

// gonextApp writes BuildGonextApp, which registers the app's files with
// the runtime.
func (g *gen) gonextApp(routes []GonextRoute) {
	g.use(GonextPkg)
	funcs := map[string]string{}
	for _, fi := range g.info.Funcs {
		funcs[fi.Name] = fi.GoName
	}
	ref := func(name string) string {
		if name == "" {
			return "nil"
		}
		goName, ok := funcs[name]
		if !ok {
			panic("gen: no function " + name)
		}
		return goName
	}
	layouts := func(ids []string) string {
		q := make([]string, len(ids))
		for i, id := range ids {
			q[i] = strconv.Quote(id)
		}
		return "[]string{" + strings.Join(q, ", ") + "}"
	}
	g.line("// BuildGonextApp registers the files of src/app.")
	g.line("func BuildGonextApp(app *gonext.App) {")
	for _, r := range routes {
		switch r.Kind {
		case "css":
			g.line("app.CSS(%s, %s)", strconv.Quote(r.Path), strconv.Quote(r.CSS))
		case "layout":
			g.line("app.Layout(%s, %s, %s)", strconv.Quote(r.Path), ref(r.Func), ref(r.Meta))
		case "loading":
			g.line("app.Loading(%s, %s)", strconv.Quote(r.Path), ref(r.Func))
		case "middleware":
			q := make([]string, len(r.Matchers))
			for i, m := range r.Matchers {
				q[i] = strconv.Quote(m)
			}
			g.line("app.Middleware([]string{%s}, %s)", strings.Join(q, ", "), ref(r.Func))
		case "page":
			g.line("app.Page(%s, %s, %s, %s)", strconv.Quote(r.Path), layouts(r.Layouts), ref(r.Func), ref(r.Meta))
		case "notfound":
			g.line("app.NotFound(%s, %s, %s)", layouts(r.Layouts), ref(r.Func), ref(r.Meta))
		case "slots":
			g.line("app.Slots(%s, %s)", strconv.Quote(r.Path), layouts(r.Names))
		case "slot", "intercept":
			method := "Slot"
			if r.Kind == "intercept" {
				method = "Intercept"
			}
			if len(r.Layouts) == 0 {
				g.line("app.%s(%q, %q, %q, %s)", method, r.Path, r.Layout, r.Name, ref(r.Func))
			} else {
				g.line("app.%sBranch(%q, %q, %q, %s, %s)", method, r.Path, r.Layout, r.Name, layouts(r.Layouts), ref(r.Func))
			}
		case "route":
			g.line("app.Route(%s, %s, %s)", strconv.Quote(r.Method), strconv.Quote(r.Path), ref(r.Func))
		default:
			panic(fmt.Sprintf("gen: unknown gonext file kind %q", r.Kind))
		}
	}
	if g.helpers["godeIsland"] {
		g.line("app.Client(godeClientJS)")
	}
	for _, fi := range check.ServerActions(g.info) {
		if w, ok := funcs["__gonextAction_"+fi.Name]; ok {
			g.line("app.Action(%s, %s)", strconv.Quote(fi.Name), w)
		}
	}
	for _, name := range g.info.ConstActions {
		if w, ok := funcs["__gonextAction_"+name]; ok {
			g.line("app.Action(%s, %s)", strconv.Quote(name), w)
		}
	}
	g.line("}")
	g.line("")
}

// actionRef is the reference a client component gets to a server action:
// the JSON of {"id": name, "args": [bound...]}.
func (g *gen) actionRef(e *syntax.CallExpr) string {
	id := e.Args[0].(*syntax.StringLit).Value
	head := strconv.Quote(`{"id":` + strconv.Quote(id) + `,"args":[`)
	if len(e.Args) == 1 {
		return strconv.Quote(`{"id":` + strconv.Quote(id) + `,"args":[]}`)
	}
	parts := make([]string, len(e.Args)-1)
	for i, a := range e.Args[1:] {
		x := g.expr(a)
		if enc := g.jsonBytes(x, g.typeOf(a), 64); enc != "" {
			parts[i] = "string(" + enc + ")"
		} else {
			g.helper("godeJSON")
			parts[i] = "godeJSON(" + x + ")"
		}
	}
	return "(" + head + " + " + strings.Join(parts, ` + "," + `) + ` + "]}")`
}

// localWebCall writes a call of the Web API's runtime in a program that
// serves no request: a handle reads nothing, and a URL is parsed as
// gonext parses it.
func (g *gen) localWebCall(e *syntax.CallExpr, name string) string {
	args := g.seq(len(e.Args), func(i int) string { return g.expr(e.Args[i]) })
	switch name {
	case "__gonextCtxHandle":
		return "float64(-1)"
	case "__gonextURL":
		name = "__gonextURLPart"
	case "__gonextReq", "__gonextHeader", "__gonextHeaderNames", "__gonextForm", "__gonextFormAll", "__gonextFormKeys", "__gonextFormOrder", "__gonextFormFiles",
		"__gonextCookie", "__gonextCookieNames", "__gonextSetCookie", "__gonextSend", "__gonextQueryGet", "__gonextQueryAll", "__gonextQueryKeys",
		"__gonextStream", "__gonextStreamWrite", "__gonextStreamEnd":
	default:
		panic("gen: " + name + " outside a Next.js app")
	}
	g.helper("godeWeb")
	return "godeWeb" + strings.TrimPrefix(name, "__gonext") + "(" + strings.Join(args, ", ") + ")"
}

// bytesIntrinsics are the Web API's functions of bytes, which need no
// request.
var bytesIntrinsics = map[string]bool{"__gonextByteAt": true, "__gonextByteLen": true, "__gonextByteSlice": true, "__gonextBytesOf": true, "__gonextUTF8Decode": true,
	"__gonextByteValues": true, "__gonextUint32Of": true, "__gonextUint32At": true, "__gonextUint32Values": true}

// cryptoIntrinsics are Web Crypto's and base64's functions.
var cryptoIntrinsics = map[string]bool{"__gonextRandomBytes": true, "__gonextRandomUUID": true, "__gonextDigest": true, "__gonextBtoa": true, "__gonextAtob": true}

func init() {
	helperDefs["godeCrypto"] = helperDef{imports: []string{"crypto/rand", "crypto/sha1", "crypto/sha256", "crypto/sha512", "encoding/base64", "strings"}, code: `
// godeCryptoRandomBytes is n random bytes, as getRandomValues fills them.
func godeCryptoRandomBytes(n float64) string {
	b := make([]byte, int(n))
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return string(b)
}

// godeCryptoDigest is subtle.digest's: of SHA-1, SHA-256, SHA-384 and
// SHA-512, by any case; nil of another algorithm.
func godeCryptoDigest(algorithm, data string) *string {
	var sum []byte
	switch strings.ToUpper(algorithm) {
	case "SHA-1":
		s := sha1.Sum([]byte(data))
		sum = s[:]
	case "SHA-256":
		s := sha256.Sum256([]byte(data))
		sum = s[:]
	case "SHA-384":
		s := sha512.Sum384([]byte(data))
		sum = s[:]
	case "SHA-512":
		s := sha512.Sum512([]byte(data))
		sum = s[:]
	default:
		return nil
	}
	out := string(sum)
	return &out
}

// godeCryptoBtoa is btoa: the base64 of the characters as bytes, nil
// where one is past U+00FF.
func godeCryptoBtoa(s string) *string {
	b := make([]byte, 0, len(s))
	for _, r := range s {
		if r > 0xff {
			return nil
		}
		b = append(b, byte(r))
	}
	out := base64.StdEncoding.EncodeToString(b)
	return &out
}

// godeCryptoAtob is atob, as Node reads base64: whitespace left out, at
// most two "=" at the end, of no padding too; the bytes as characters,
// and "length" or "character" where it fails.
func godeCryptoAtob(s string) []string {
	var data strings.Builder
	count, equals := 0, 0
	for _, r := range s {
		switch {
		case r == '\t' || r == '\n' || r == '\f' || r == '\r' || r == ' ':
			continue
		case r == '=':
			equals++
		case r < 0x80 && (r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '+' || r == '/'):
			if equals > 0 {
				return []string{"", "character"}
			}
			data.WriteRune(r)
		default:
			return []string{"", "character"}
		}
		count++
		if equals > 2 {
			return []string{"", "character"}
		}
	}
	rest := count % 4
	if rest == 0 {
		rest = (count - equals) % 4
	} else if equals > 0 {
		return []string{"", "character"}
	}
	if rest == 1 {
		return []string{"", "length"}
	}
	raw, err := base64.RawStdEncoding.DecodeString(data.String())
	if err != nil {
		return []string{"", "character"}
	}
	var out strings.Builder
	for _, c := range raw {
		out.WriteRune(rune(c))
	}
	return []string{out.String(), ""}
}
`}
	helperDefs["godeBytes"] = helperDef{imports: []string{"encoding/binary", "math", "strings", "unicode/utf8"}, code: `
// The bytes of a Uint8Array, held as a Go string holds them.
func godeBytesByteLen(b string) float64 { return float64(len(b)) }

// godeBytesByteValues is the bytes' numbers, as for...of reads them.
func godeBytesByteValues(b string) []float64 {
	out := make([]float64, len(b))
	for i := 0; i < len(b); i++ {
		out[i] = float64(b[i])
	}
	return out
}

// godeBytesUint32Of is the bytes of numbers, each as a Uint32Array keeps
// it: modulo 2^32, little-endian.
func godeBytesUint32Of(xs []float64) string {
	out := make([]byte, 4*len(xs))
	for i, x := range xs {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			continue
		}
		v := math.Mod(math.Trunc(x), 4294967296)
		if v < 0 {
			v += 4294967296
		}
		binary.LittleEndian.PutUint32(out[4*i:], uint32(v))
	}
	return string(out)
}

// godeBytesUint32At is xs[i] of a Uint32Array: the number, nil where i is
// not an index.
func godeBytesUint32At(b string, i float64) *float64 {
	if i != math.Trunc(i) || i < 0 || i >= float64(len(b)/4) {
		return nil
	}
	v := float64(binary.LittleEndian.Uint32([]byte(b[4*int(i):])))
	return &v
}

// godeBytesUint32Values is a Uint32Array's numbers.
func godeBytesUint32Values(b string) []float64 {
	out := make([]float64, len(b)/4)
	for i := range out {
		out[i] = float64(binary.LittleEndian.Uint32([]byte(b[4*i:])))
	}
	return out
}

// godeBytesByteAt is bytes[i]: the byte, nil where i is not an index.
func godeBytesByteAt(b string, i float64) *float64 {
	if i != math.Trunc(i) || i < 0 || i >= float64(len(b)) {
		return nil
	}
	v := float64(b[int(i)])
	return &v
}

// godeBytesByteSlice is subarray(start, end): from the end where negative,
// within the bytes.
func godeBytesByteSlice(b string, start, end float64) string {
	n := float64(len(b))
	at := func(i float64) int {
		if math.IsNaN(i) {
			return 0
		}
		i = math.Trunc(i)
		if i < 0 {
			i = math.Max(n+i, 0)
		}
		return int(math.Min(i, n))
	}
	s, e := at(start), at(end)
	if e < s {
		return ""
	}
	return b[s:e]
}

// godeBytesBytesOf is the bytes of numbers, each as a Uint8Array keeps it:
// modulo 256.
func godeBytesBytesOf(xs []float64) string {
	out := make([]byte, len(xs))
	for i, x := range xs {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			continue
		}
		out[i] = byte(int64(math.Trunc(x)) & 0xff)
	}
	return string(out)
}

// godeBytesUTF8Decode reads b as UTF-8, invalid bytes as U+FFFD; of
// stream, the bytes of a character b ends inside of are left, second.
func godeBytesUTF8Decode(b string, stream bool) []string {
	rest := ""
	if stream {
		// A character cut at the end: its first bytes, kept.
		for i := len(b) - 1; i >= 0 && i >= len(b)-3; i-- {
			if !utf8.RuneStart(b[i]) {
				continue
			}
			if !utf8.FullRuneInString(b[i:]) {
				rest, b = b[i:], b[:i]
			}
			break
		}
	}
	if utf8.ValidString(b) {
		return []string{b, rest}
	}
	var out strings.Builder
	for i := 0; i < len(b); {
		r, n := utf8.DecodeRuneInString(b[i:])
		if r != utf8.RuneError || n > 1 {
			out.WriteString(b[i : i+n])
			i += n
			continue
		}
		// One U+FFFD for the bytes of a character that start well and
		// stop short, as the Encoding Standard reads them; one for a
		// byte that starts none.
		c, need := b[i], 0
		lo, hi := byte(0x80), byte(0xbf)
		switch {
		case c >= 0xc2 && c <= 0xdf:
			need = 1
		case c >= 0xe0 && c <= 0xef:
			need = 2
			if c == 0xe0 {
				lo = 0xa0
			} else if c == 0xed {
				hi = 0x9f
			}
		case c >= 0xf0 && c <= 0xf4:
			need = 3
			if c == 0xf0 {
				lo = 0x90
			} else if c == 0xf4 {
				hi = 0x8f
			}
		}
		j := i + 1
		for k := 0; k < need && j < len(b) && b[j] >= lo && b[j] <= hi; k++ {
			lo, hi = 0x80, 0xbf
			j++
		}
		out.WriteRune(utf8.RuneError)
		i = j
	}
	return []string{out.String(), rest}
}`}
	helperDefs["godeWeb"] = helperDef{imports: []string{"net/url", "strings"}, code: `
// The Web API's runtime in a program that is not a Next.js app: it
// serves no request, so a request's handle reads nothing; URLs and query
// strings are parsed as gonext parses them.
func godeWebReq(h float64, key string) string              { return "" }
func godeWebHeader(h float64, name string) *string         { return nil }
func godeWebHeaderNames(h float64) []string                { return nil }
func godeWebForm(h float64, name string) *string           { return nil }
func godeWebFormAll(h float64, name string) []string       { return nil }
func godeWebFormKeys(h float64) []string                   { return nil }
func godeWebFormOrder(h float64) []string                  { return nil }
func godeWebFormFiles(h float64, name string) []string     { return nil }
func godeWebCookie(h float64, name string) *string         { return nil }
func godeWebCookieNames(h float64) []string                { return nil }
func godeWebSend(h, status float64, headers []string, body string) {}
func godeWebStream(h, status float64, headers []string, cancel func()) {}
func godeWebStreamWrite(h float64, chunk string)                    {}
func godeWebStreamEnd(h float64)                                     {}
func godeWebSetCookie(h float64, name, value string, maxAge float64, path string, httpOnly, secure bool, sameSite string) {
}

// godeWebURLPart reads a part of an absolute URL, or of one relative to
// base: href, origin, protocol, username, password, host, hostname, port,
// pathname, search, hash; "valid" is "1" if it is a URL.
func godeWebURLPart(raw, base, part string) string {
	u, err := url.Parse(raw)
	if err == nil && base != "" {
		var b *url.URL
		if b, err = url.Parse(base); err == nil {
			u = b.ResolveReference(u)
		}
	}
	if part == "valid" {
		// Whether new URL(raw, base) is a URL, or throws.
		if err != nil || u.Scheme == "" {
			return ""
		}
		return "1"
	}
	if err != nil || u.Scheme == "" {
		panic("gode: invalid URL " + raw)
	}
	switch part {
	case "username", "password":
		if u.User == nil {
			return ""
		}
		user, pass, _ := strings.Cut(u.User.String(), ":")
		if part == "username" {
			return user
		}
		return pass
	case "href":
		return u.String()
	case "origin":
		return u.Scheme + "://" + u.Host
	case "protocol":
		return u.Scheme + ":"
	case "host":
		return u.Host
	case "hostname":
		return u.Hostname()
	case "port":
		return u.Port()
	case "pathname":
		if u.Path == "" {
			return "/"
		}
		return u.EscapedPath()
	case "search":
		if u.RawQuery == "" {
			return ""
		}
		return "?" + u.RawQuery
	case "hash":
		if u.Fragment == "" {
			return ""
		}
		return "#" + u.EscapedFragment()
	}
	panic("gode: unknown URL part " + part)
}

// godeWebQueryGet reads a parameter of a query string, nil when it is not
// there.
func godeWebQueryGet(search, name string) *string {
	vs, _ := url.ParseQuery(strings.TrimPrefix(search, "?"))
	if v, ok := vs[name]; ok && len(v) > 0 {
		return &v[0]
	}
	return nil
}

// godeWebQueryAll reads every value of a parameter of a query string.
func godeWebQueryAll(search, name string) []string {
	vs, _ := url.ParseQuery(strings.TrimPrefix(search, "?"))
	return append([]string{}, vs[name]...)
}

// godeWebQueryKeys lists the parameters of a query string, in order, once
// each.
func godeWebQueryKeys(search string) []string {
	var out []string
	seen := map[string]bool{}
	for _, kv := range strings.Split(strings.TrimPrefix(search, "?"), "&") {
		if kv == "" {
			continue
		}
		k, _, _ := strings.Cut(kv, "=")
		if k, err := url.QueryUnescape(k); err == nil && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}`}
}

func init() {
	helperDefs["godeFetch"] = helperDef{deps: []string{"godeHeld", "godeNamedError"}, imports: []string{"context", "errors", "io", "net/http", "sort", "strconv", "strings", "time"}, code: `
// godeFetch is fetch's request: sent with net/http while the function
// waits without its lock. It gives the status, its text, the body and the
// headers, a name and a value each; a TypeError, "fetch failed", when it
// cannot be sent, and a TimeoutError when timeoutMs (-1 for none) passes
// first.
func godeFetch(ctx context.Context, method, url string, headers []string, body *string, timeoutMs float64) ([]string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	godeWait(ctx)
	defer godeResume(ctx)
	if timeoutMs >= 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(timeoutMs*float64(time.Millisecond)))
		defer cancel()
	}
	var reader io.Reader
	if body != nil {
		reader = strings.NewReader(*body)
	}
	req, err := http.NewRequestWithContext(ctx, strings.ToUpper(method), url, reader)
	if err != nil {
		return nil, &godeNamedError{name: "TypeError", msg: "fetch failed"}
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Add(headers[i], headers[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err == nil {
		defer resp.Body.Close()
		var data []byte
		data, err = io.ReadAll(resp.Body)
		if err == nil {
			text := strings.TrimSpace(strings.TrimPrefix(resp.Status, strconv.Itoa(resp.StatusCode)))
			out := []string{strconv.Itoa(resp.StatusCode), text, string(data)}
			names := make([]string, 0, len(resp.Header))
			for name := range resp.Header {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				for _, v := range resp.Header[name] {
					out = append(out, strings.ToLower(name), v)
				}
			}
			return out, nil
		}
	}
	if errors.Is(err, context.DeadlineExceeded) && timeoutMs >= 0 {
		return nil, &godeNamedError{name: "TimeoutError", msg: "The operation was aborted due to timeout"}
	}
	return nil, &godeNamedError{name: "TypeError", msg: "fetch failed"}
}`}
}
