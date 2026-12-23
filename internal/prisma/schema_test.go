package prisma

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseShop(t *testing.T) {
	src, err := os.ReadFile("testdata/shop/schema.prisma")
	if err != nil {
		t.Fatal(err)
	}
	s, err := Parse(string(src))
	if err != nil {
		t.Fatal(err)
	}
	if s.Provider != "postgresql" || s.URLEnv != "SHOP_DATABASE_URL" {
		t.Errorf("datasource: %q %q", s.Provider, s.URLEnv)
	}
	c := s.Model("Customer")
	if c == nil || len(c.Scalars()) != 11 {
		t.Fatalf("Customer: %+v", c)
	}
	if f := c.Field("tags"); !f.List || f.Default == nil || !f.Default.Set {
		t.Errorf("tags: %+v", f)
	}
	if f := c.Field("id"); !f.ID || f.Default.Func != "cuid" {
		t.Errorf("id: %+v", f)
	}
	if f := c.Field("orders"); f.Kind != Object || !f.List {
		t.Errorf("orders: %+v", f)
	}
	names := []string{}
	for _, u := range c.Uniques {
		names = append(names, u.Name)
	}
	if got := strings.Join(names, " "); got != "id tenantId_email" {
		t.Errorf("uniques: %s", got)
	}
	o := s.Model("Order")
	if f := o.Field("customer"); f.Relation == nil || strings.Join(f.Relation.Fields, ",") != "customerId" || f.Relation.OnDelete != "Cascade" {
		t.Errorf("customer: %+v", f.Relation)
	}
	if f := o.Field("status"); f.Kind != EnumK || f.Default.Value != ident("PENDING") {
		t.Errorf("status: %+v %+v", f, f.Default)
	}
	if f := o.Field("total"); f.DBType != "Decimal" {
		t.Errorf("total: %+v", f)
	}
	if f := o.Field("number"); f.Default.Func != "autoincrement" {
		t.Errorf("number: %+v", f.Default)
	}
	if e := s.Enum("OrderStatus"); e == nil || strings.Join(e.Values, ",") != "PENDING,PAID,CANCELLED" {
		t.Errorf("enum: %+v", e)
	}
}

// TestParseSchemas reads the schemas of GODE_PRISMA_SCHEMAS, a directory
// searched for *.prisma, when it is set.
func TestParseSchemas(t *testing.T) {
	dir := os.Getenv("GODE_PRISMA_SCHEMAS")
	if dir == "" {
		t.Skip("GODE_PRISMA_SCHEMAS is not set")
	}
	n := 0
	filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() && d.Name() == "node_modules" {
			return filepath.SkipDir
		}
		if !strings.HasSuffix(path, ".prisma") {
			return nil
		}
		src, _ := os.ReadFile(path)
		s, err := Parse(string(src))
		if err != nil {
			t.Errorf("%s: %v", path, err)
			return nil
		}
		for _, m := range s.Models {
			for _, f := range m.Fields {
				if f.Kind == Object && f.List && f.Relation != nil && len(f.Relation.Fields) > 0 {
					t.Errorf("%s: %s.%s, a list, holds the foreign key", path, m.Name, f.Name)
				}
			}
			if len(m.PrimaryKey) == 0 {
				t.Errorf("%s: %s has no primary key", path, m.Name)
			}
		}
		if _, err := json.Marshal(s); err != nil {
			t.Error(err)
		}
		n++
		return nil
	})
	t.Logf("%d schemas", n)
}

func TestClientWrites(t *testing.T) {
	src, _ := os.ReadFile("testdata/shop/schema.prisma")
	s, err := Parse(string(src))
	if err != nil {
		t.Fatal(err)
	}
	if dir := os.Getenv("GODE_PRISMA_CLIENT_OUT"); dir != "" {
		os.WriteFile(dir, []byte(Client(s)), 0o644)
	}
	inc := &Node{Keys: []string{"include"}, Vals: map[string]*Node{"include": {Keys: []string{"orders"}, Vals: map[string]*Node{"orders": {True: true}}}}}
	got := s.Payload("Customer", "findFirst", inc, "")
	if !strings.Contains(got, "{ id: string; tenantId: string; email: string;") || !strings.Contains(got, "orders: (Prisma__Order)[]") || !strings.HasSuffix(got, " | null") {
		t.Errorf("payload: %s", got)
	}
	// Of no select, omit or include: the model's own type.
	if got := s.Payload("Customer", "findMany", nil, ""); got != "(Prisma__Customer)[]" {
		t.Errorf("whole payload: %s", got)
	}
	omit := &Node{Keys: []string{"omit"}, Vals: map[string]*Node{"omit": {Keys: []string{"email"}, Vals: map[string]*Node{"email": {True: true}}}}}
	if got := s.Payload("Customer", "findMany", omit, ""); strings.Contains(got, "Prisma__Customer") || strings.Contains(got, "email") {
		t.Errorf("omit payload: %s", got)
	}
}
