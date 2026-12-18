package gen

import (
	"strconv"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

func init() {
	helperDefs["godeUUID"] = helperDef{imports: []string{"crypto/md5", "crypto/rand", "crypto/sha1", "encoding/hex", "fmt", "regexp", "strconv", "strings", "sync", "time"}, deps: []string{"godeRandomUUID", "godeNamedError"}, code: `
// godeUUIDRx is what uuid's validate takes: a UUID of versions 1 to 8,
// NIL or MAX, in either case.
var godeUUIDRx = regexp.MustCompile("(?i)^(?:[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}|00000000-0000-0000-0000-000000000000|ffffffff-ffff-ffff-ffff-ffffffffffff)$")

func godeUUIDValidate(v any) bool {
	s, ok := v.(string)
	return ok && godeUUIDRx.MatchString(s)
}

func godeUUIDVersion(s string) (float64, error) {
	if !godeUUIDValidate(s) {
		return 0, &godeNamedError{"TypeError", "Invalid UUID"}
	}
	n, _ := strconv.ParseUint(s[14:15], 16, 8)
	return float64(n), nil
}

func godeUUIDString(b []byte) string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// godeUUIDv7 is uuid's v7: the time in milliseconds, then a sequence that
// starts at random each millisecond and counts up within one, so that the
// UUIDs one program makes sort in the order it made them.
var godeUUIDv7State struct {
	sync.Mutex
	msecs int64
	seq   uint32
	set   bool
}

func godeUUIDv7() string {
	var r [16]byte
	if _, err := rand.Read(r[:]); err != nil {
		panic(err)
	}
	now := time.Now().UnixMilli()
	st := &godeUUIDv7State
	st.Lock()
	if !st.set || now > st.msecs {
		st.seq = uint32(r[6])<<23 | uint32(r[7])<<16 | uint32(r[8])<<8 | uint32(r[9])
		st.msecs = now
		st.set = true
	} else {
		st.seq++
		if st.seq == 0 {
			st.msecs++
		}
	}
	msecs, seq := st.msecs, st.seq
	st.Unlock()
	var b [16]byte
	for i := 0; i < 6; i++ {
		b[i] = byte(msecs >> (40 - 8*i))
	}
	b[6] = 0x70 | byte(seq>>28)&0x0f
	b[7] = byte(seq >> 20)
	b[8] = 0x80 | byte(seq>>14)&0x3f
	b[9] = byte(seq >> 6)
	b[10] = byte(seq<<2) | r[10]&0x03
	copy(b[11:], r[11:16])
	return godeUUIDString(b[:])
}

// godeUUIDName is v3 (MD5) and v5 (SHA-1): the hash of the namespace's
// bytes and the name's, as a UUID of that version.
func godeUUIDName(version byte, name, namespace string) (string, error) {
	ns, err := hex.DecodeString(strings.ReplaceAll(namespace, "-", ""))
	if !godeUUIDValidate(namespace) || err != nil || len(ns) != 16 {
		return "", &godeNamedError{"TypeError", "Invalid UUID"}
	}
	var sum []byte
	if version == 3 {
		h := md5.Sum(append(ns, name...))
		sum = h[:]
	} else {
		h := sha1.Sum(append(ns, name...))
		sum = h[:16]
	}
	sum[6] = sum[6]&0x0f | version<<4
	sum[8] = sum[8]&0x3f | 0x80
	return godeUUIDString(sum), nil
}
`}
}

// uuidCall is a call of the npm package uuid.
func (g *gen) uuidCall(e *syntax.CallExpr, ci *check.CallInfo) string {
	g.helper("godeUUID")
	switch ci.Builtin {
	case "uuid.v4":
		return "godeRandomUUID()"
	case "uuid.v7":
		return "godeUUIDv7()"
	case "uuid.validate":
		return "godeUUIDValidate(" + g.valueAs(e.Args[0], check.Unknown) + ")"
	case "uuid.version":
		tmp := g.temp()
		g.line("%s, %sErr := godeUUIDVersion(%s)", tmp, tmp, g.expr(e.Args[0]))
		g.line("if %sErr != nil {", tmp)
		g.fail(tmp + "Err")
		g.line("}")
		return tmp
	case "uuid.v3", "uuid.v5":
		tmp := g.temp()
		version := ci.Builtin[len("uuid.v"):]
		g.line("%s, %sErr := godeUUIDName(%s, %s, %s)", tmp, tmp, version, g.expr(e.Args[0]), g.expr(e.Args[1]))
		g.line("if %sErr != nil {", tmp)
		g.fail(tmp + "Err")
		g.line("}")
		return tmp
	}
	panic("gen: uuid call " + ci.Builtin)
}

// uuidNamespace is v5.DNS or v5.URL.
func uuidNamespace(e *syntax.MemberExpr) string {
	return strconv.Quote(check.UUIDNamespaces[e.Name])
}
