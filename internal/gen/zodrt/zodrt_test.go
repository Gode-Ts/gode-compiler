package zodrt

import (
	"encoding/json"
	"math"
	"testing"
)

// issuesJSON is JSON.stringify(err.issues) as zod 4.6.7 writes it.
func issuesJSON(t *testing.T, s *godeZod, v any) string {
	t.Helper()
	_, err := godeZParse(s, v)
	if err == nil {
		return ""
	}
	var c []map[string]any
	if e := json.Unmarshal([]byte(err.Error()), &c); e != nil {
		t.Fatalf("message is not JSON: %v\n%s", e, err.Error())
	}
	return godeZCompact(err.Issues)
}

func godeZCompact(v any) string {
	out := godeZPretty(v, "")
	var x any
	_ = json.Unmarshal([]byte(out), &x)
	return compactOrdered(out)
}

// compactOrdered drops the indentation JSON.stringify(v, null, 2) adds,
// keeping the order of keys.
func compactOrdered(s string) string {
	var b []byte
	in := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if in {
			b = append(b, c)
			if c == '\\' && i+1 < len(s) {
				i++
				b = append(b, s[i])
			} else if c == '"' {
				in = false
			}
			continue
		}
		switch c {
		case '"':
			in = true
			b = append(b, c)
		case ' ', '\n':
		default:
			b = append(b, c)
		}
	}
	return string(b)
}

func TestIssuesMatchZod(t *testing.T) {
	msg := "falta @"
	cases := []struct {
		name string
		s    *godeZod
		v    any
		want string
	}{
		{"str", godeZNew("string", nil), 5.0, `[{"expected":"string","code":"invalid_type","path":[],"message":"Invalid input: expected string, received number"}]`},
		{"undef", godeZNew("string", nil), godeZUndef, `[{"expected":"string","code":"invalid_type","path":[],"message":"Invalid input: expected string, received undefined"}]`},
		{"min", godeZNew("string", nil).MinLength(2, nil), "a", `[{"origin":"string","code":"too_small","minimum":2,"inclusive":true,"path":[],"message":"Too small: expected string to have >=2 characters"}]`},
		{"length", godeZNew("string", nil).Length(2, nil), "abc", `[{"origin":"string","code":"too_big","maximum":2,"inclusive":true,"exact":true,"path":[],"message":"Too big: expected string to have exactly 2 characters"}]`},
		{"email", godeZNew("string", nil).Format("email", nil), "x", `[{"origin":"string","code":"invalid_format","format":"email","pattern":"/^(?:[A-Za-z0-9_'+\\-]+\\.)*[A-Za-z0-9_'+\\-]*[A-Za-z0-9_+-]@(?:[A-Za-z0-9][A-Za-z0-9\\-]*\\.)+[A-Za-z]{2,}$/","path":[],"message":"Invalid email address"}]`},
		{"url", godeZNew("string", nil).Format("url", nil), "nope", `[{"code":"invalid_format","format":"url","path":[],"message":"Invalid URL"}]`},
		{"nan", godeZNew("number", nil), math.NaN(), `[{"expected":"number","code":"invalid_type","received":"NaN","path":[],"message":"Invalid input: expected number, received NaN"}]`},
		{"int", godeZNew("number", nil).Int(nil), 1.5, `[{"expected":"int","format":"safeint","code":"invalid_type","path":[],"message":"Invalid input: expected int, received number"}]`},
		{"positive", godeZNew("number", nil).Gt(0, false, nil), 0.0, `[{"origin":"number","code":"too_small","minimum":0,"inclusive":false,"path":[],"message":"Too small: expected number to be >0"}]`},
		{"enum", godeZEnum(nil, "a", "b"), "c", `[{"code":"invalid_value","values":["a","b"],"path":[],"message":"Invalid option: expected one of \"a\"|\"b\""}]`},
		{"literal", godeZLiteral(nil, "a"), "b", `[{"code":"invalid_value","values":["a"],"path":[],"message":"Invalid input: expected \"a\""}]`},
		{"array", godeZArray(godeZNew("string", nil), nil), []any{"a", 1.0}, `[{"expected":"string","code":"invalid_type","path":[1],"message":"Invalid input: expected string, received number"}]`},
		{"object", godeZObject(nil, "a", godeZNew("string", nil)), godeZNewObj(), `[{"expected":"string","code":"invalid_type","path":["a"],"message":"Invalid input: expected string, received undefined"}]`},
		{"refine", godeZNew("string", nil).Refine(func(v any) bool { return false }, &msg, nil, false), "x", `[{"code":"custom","path":[],"message":"falta @"}]`},
	}
	for _, c := range cases {
		if got := issuesJSON(t, c.s, c.v); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
	strict := godeZObject(nil).Strict()
	in := godeZNewObj()
	in.set("extra", 1.0)
	in.set("more", 2.0)
	if got, want := issuesJSON(t, strict, in), `[{"code":"unrecognized_keys","keys":["extra","more"],"path":[],"message":"Unrecognized keys: \"extra\", \"more\""}]`; got != want {
		t.Errorf("strict:\n got %s\nwant %s", got, want)
	}
	if v, err := godeZParse(godeZCoerce("number", nil), "42"); err != nil || v != 42.0 {
		t.Errorf("coerce: %v %v", v, err)
	}
}
