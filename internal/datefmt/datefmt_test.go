package datefmt

import "testing"

func TestKey(t *testing.T) {
	for _, c := range []struct {
		kind int
		opts map[string]string
		want string
	}{
		{DateString, nil, "year=numeric,month=numeric,day=numeric"},
		{TimeString, nil, "hour=numeric,minute=numeric,second=numeric"},
		{String, nil, "year=numeric,month=numeric,day=numeric,hour=numeric,minute=numeric,second=numeric"},
		{Format, nil, "year=numeric,month=numeric,day=numeric"},
		{DateString, map[string]string{"month": "short"}, "month=short"},
		{DateString, map[string]string{"hour": "2-digit"}, "year=numeric,month=numeric,day=numeric,hour=2-digit"},
		{TimeString, map[string]string{"hour": "2-digit", "minute": "2-digit", "hour12": "false"}, "hour=2-digit,minute=2-digit,hour12=false"},
		{String, map[string]string{"weekday": "long", "hour12": "true"}, "weekday=long"},
		{String, map[string]string{"dateStyle": "medium", "timeStyle": "short"}, "dateStyle=medium,timeStyle=short"},
		{DateString, map[string]string{"dateStyle": "full", "hour12": "true"}, "dateStyle=full"},
	} {
		got, err := Key(c.kind, c.opts)
		if err != nil || got != c.want {
			t.Errorf("Key(%d, %v) = %q, %v; want %q", c.kind, c.opts, got, err, c.want)
		}
	}
	for _, opts := range []map[string]string{
		{"month": "narrow"}, {"era": "long"}, {"minute": "2-digit"}, {"dateStyle": "short", "year": "numeric"},
	} {
		if _, err := Key(String, opts); err == nil {
			t.Errorf("Key(%v) should fail", opts)
		}
	}
	if _, err := Key(DateString, map[string]string{"timeStyle": "short"}); err == nil {
		t.Error("toLocaleDateString with timeStyle should fail")
	}
}

func TestTemplate(t *testing.T) {
	loc, ok := Resolve("es_AR.UTF-8")
	if !ok || loc != "es-AR" {
		t.Fatalf("Resolve = %q, %v", loc, ok)
	}
	if l, _ := Resolve("es-ZZ"); l != "es" {
		t.Fatalf("Resolve(es-ZZ) = %q", l)
	}
	key, _ := Key(DateString, map[string]string{"weekday": "long", "year": "numeric", "month": "long", "day": "numeric"})
	tmpl, ok := Template("en-US", key)
	if !ok || len(NameRefs(tmpl)) != 2 {
		t.Fatalf("Template = %q, %v", tmpl, ok)
	}
}
