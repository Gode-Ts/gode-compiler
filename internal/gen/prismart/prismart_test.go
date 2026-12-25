package prismart

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/prisma"
)

// testClient opens a client of the shop schema on GODE_TEST_POSTGRES_URL,
// in a schema of its own made from testdata's SQL.
func testClient(t *testing.T) float64 {
	t.Helper()
	base := os.Getenv("GODE_TEST_POSTGRES_URL")
	if base == "" {
		t.Skip("GODE_TEST_POSTGRES_URL is not set")
	}
	src, err := os.ReadFile("../../prisma/testdata/shop/schema.prisma")
	if err != nil {
		t.Fatal(err)
	}
	ddl, err := os.ReadFile("../../prisma/testdata/shop/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	s, err := prisma.Parse(string(src))
	if err != nil {
		t.Fatal(err)
	}
	js, _ := json.Marshal(s)
	dsn, _, _, _ := godePDSN(base)
	db, err := sql.Open("postgres", strings.Replace(dsn, "sslmode=require", "sslmode=disable", 1))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	schema := "godep_rt"
	for _, q := range []string{"DROP SCHEMA IF EXISTS " + schema + " CASCADE", "CREATE SCHEMA " + schema} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	tx, _ := db.Begin()
	tx.Exec("SET LOCAL search_path TO " + schema)
	if _, err := tx.Exec(strings.ReplaceAll(string(ddl), "public.", "")); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	u := base
	if strings.Contains(u, "?") {
		u += "&schema=" + schema
	} else {
		u += "?schema=" + schema
	}
	return godePrismaOpen(string(js), u)
}

func run(t *testing.T, h float64, model, action, args string) string {
	t.Helper()
	out, err := godePrismaRun(context.Background(), h, model, action, args)
	if err != nil {
		t.Fatalf("%s.%s(%s): %v", model, action, args, err)
	}
	return string(out)
}

func TestRuntimeSmoke(t *testing.T) {
	h := testClient(t)
	ctx := context.Background()
	run(t, h, "Customer", "create", `{"data":{"tenantId":"t1","email":"a@x","name":"A","tags":["x"],"orders":{"create":[{"tenantId":"t1","total":{"d":"10.50"},"lines":{"create":{"sku":"S","quantity":2,"price":1.5}}}]}}}`)
	got := run(t, h, "Customer", "findMany", `{"select":{"email":true,"tags":true,"orders":{"select":{"total":true,"status":true,"lines":{"select":{"sku":true,"quantity":true}}}}}}`)
	want := `[{"email":"a@x","tags":["x"],"orders":[{"total":{"d":"10.5"},"status":"PENDING","lines":[{"sku":"S","quantity":2}]}]}]`
	if got != want {
		t.Errorf("findMany:\n got %s\nwant %s", got, want)
	}
	if got := run(t, h, "Customer", "count", `{"where":{"email":{"contains":"A","mode":"insensitive"}}}`); got != "1" {
		t.Errorf("count: %s", got)
	}
	if _, err := godePrismaRun(ctx, h, "Customer", "create", `{"data":{"tenantId":"t1","email":"a@x"}}`); err == nil || !strings.Contains(err.Error(), "P2002") || !strings.Contains(err.Error(), `"target":["tenantId","email"]`) {
		t.Errorf("duplicate: %v", err)
	}
	got = run(t, h, "OrderLine", "aggregate", `{"_sum":{"quantity":true},"_avg":{"price":true},"_count":{"_all":true}}`)
	if got != `{"_count":{"_all":1},"_avg":{"price":1.5},"_sum":{"quantity":2}}` {
		t.Errorf("aggregate: %s", got)
	}
	tx, err := godePrismaBegin(ctx, h, "")
	if err != nil {
		t.Fatal(err)
	}
	run(t, tx, "Customer", "create", `{"data":{"tenantId":"t2","email":"b@x"}}`)
	if err := godePrismaEnd(ctx, tx, false); err != nil {
		t.Fatal(err)
	}
	if got := run(t, h, "Customer", "count", `{}`); got != "1" {
		t.Errorf("after rollback: %s", got)
	}
	rows, err := godePrismaRaw[[]map[string]any](ctx, h, `SELECT COUNT(*)::int AS n, $1::text AS t`, `["x"]`, false)
	if err != nil || len(rows) != 1 || rows[0]["n"] != float64(1) || rows[0]["t"] != "x" {
		t.Errorf("raw: %v %v", rows, err)
	}
}

// TestCores: Prisma's pool counts physical CPUs, a core for each pair of
// physical id and core id; a /proc/cpuinfo without them has none.
func TestCores(t *testing.T) {
	info := ""
	for _, c := range []struct{ physical, core string }{{"0", "0"}, {"0", "1"}, {"0", "0"}, {"0", "1"}, {"1", "0"}, {"1", "0"}} {
		info += "processor\t: x\nphysical id\t: " + c.physical + "\ncore id\t\t: " + c.core + "\n\n"
	}
	if got := godePCores(info); got != 3 {
		t.Errorf("cores = %d, want 3", got)
	}
	if got := godePCores("processor\t: 0\nBogoMIPS\t: 50.00\n"); got != 0 {
		t.Errorf("cores of an arm cpuinfo = %d, want 0", got)
	}
}
