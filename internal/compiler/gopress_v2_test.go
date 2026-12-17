package compiler_test

import (
	"strings"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/compiler"
	"github.com/Gode-Ts/gode-compiler/internal/config"
)

func compileGopressV2(src string) compiler.Result {
	cfg := config.Default().WithPackage("app")
	cfg.Framework = "gopress" // the typed pipeline is the default
	return compiler.CompileFile("app.ts", []byte(src), cfg)
}

func TestGopressV2BuildsApp(t *testing.T) {
	result := compileGopressV2(`
import gopress, { Router, Request, Response } from "gopress"

const app = gopress()
const api = Router()
let hits = 0

api.get("/items/:id", async (req: Request, res: Response) => {
  hits++
  res.status(200).json({ id: req.params.id, q: req.query.q ?? "none", hits })
})

app.use("/api", api)

export default app
`)
	if result.Diagnostics.HasErrors() {
		t.Fatalf("unexpected diagnostics:\n%s", result.Diagnostics.String())
	}
	for _, want := range []string{
		"func BuildGopressApp() *gopress.App {",
		"app := gopress.New()",
		"api := gopress.Router()",
		`api.HandleFastOptions("GET", "/items/:id", gopress.FastRequestOptions{Query: true}, func(req *gopress.Request, res *gopress.Response) error {`,
		"godeMu.Lock()",
		`req.Param("id")`,
		`godeLookup(req.Query, "q")`,
		"res.Status(200).JSONBytes(godeEncode1(",
		`app.Use("/api", api)`,
		"return app",
	} {
		if !strings.Contains(result.Go, want) {
			t.Errorf("generated Go missing %q:\n%s", want, result.Go)
		}
	}
}

func TestGopressV2Diagnostics(t *testing.T) {
	cases := map[string]struct{ src, want string }{
		"listen": {`import gopress from "gopress"
const app = gopress()
app.listen(3000)`, "app.ts:3:1 GODE_SUBSET_001 error: gode starts the server"},
		"error handler in route": {`import gopress, { Request, Response, NextFunction } from "gopress"
const app = gopress()
app.get("/", (err: Error, req: Request, res: Response, next: NextFunction) => {
  res.send("x")
})`, "error handlers (err, req, res, next) can only be passed to use()"},
		"query may be missing": {`import gopress, { Request, Response } from "gopress"
const app = gopress()
app.get("/", (req: Request, res: Response) => {
  res.send(req.query.q.toUpperCase())
})`, "app.ts:4:12 GODE_TYPE_002 error: req.query.q may be null; check it first"},
		"json of a function": {`import gopress, { Request, Response } from "gopress"
const app = gopress()
function f(): number {
  return 1
}
app.get("/", (req: Request, res: Response) => {
  res.json(f)
})`, "res.json cannot send a"},
		"unknown export": {`import gopress, { express } from "gopress"`, `gopress has no export "express"`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			result := compileGopressV2(tc.src)
			if !strings.Contains(result.Diagnostics.String(), tc.want) {
				t.Fatalf("want %q in:\n%s", tc.want, result.Diagnostics.String())
			}
		})
	}
}

func TestGopressV2RouteMetadata(t *testing.T) {
	result := compileGopressV2(`
import gopress, { Router } from "gopress"
const app = gopress()
const api = Router()
api.get("/users/:id", (req, res) => {
  res.send(req.params.id)
})
app.route("/thing").get((req, res) => {
  res.send("a")
}).post((req, res) => {
  res.sendStatus(204)
})
app.use("/api", api)
export default app
`)
	if result.Diagnostics.HasErrors() {
		t.Fatalf("unexpected diagnostics:\n%s", result.Diagnostics.String())
	}
	for _, want := range []string{
		`"receiver": "api",` + "\n" + `      "method": "GET",` + "\n" + `      "path": "/users/:id"`,
		`"method": "POST",` + "\n" + `      "path": "/thing"`,
		`"method": "GET",` + "\n" + `      "path": "/thing"`,
		`"target": "api"`,
	} {
		if !strings.Contains(result.Metadata, want) {
			t.Errorf("metadata missing %q:\n%s", want, result.Metadata)
		}
	}
}

// req.body and its kin stand for the request until a key is read; given
// whole as unknown, to a function of the program or of an npm package,
// they are the request's maps.
func TestGopressV2RequestMapsAsUnknown(t *testing.T) {
	result := compileGopressV2(`
import gopress, { Request, Response } from "gopress"

const app = gopress()
app.use(gopress.json())

function show(v: unknown): string {
  return JSON.stringify(v)
}

app.post("/echo", async (req: Request, res: Response) => {
  res.status(200).send(show(req.body) + show(req.query) + show(req.headers) + show(req.cookies))
})

export default app
`)
	if result.Diagnostics.HasErrors() {
		t.Fatalf("unexpected diagnostics:\n%s", result.Diagnostics.String())
	}
	for _, want := range []string{"Show(req.Body)", "Show(req.Query)", "Show(req.Headers)", "Show(req.Cookies)"} {
		if !strings.Contains(result.Go, want) {
			t.Errorf("generated Go missing %q:\n%s", want, result.Go)
		}
	}
	if strings.Contains(result.Go, "Show(req)") {
		t.Errorf("the request itself is given as unknown:\n%s", result.Go)
	}
}

// A service held in a module const, whose repository is a port that a
// class over SQLite implements: handlers that only query share the lock,
// those that write take it alone.
func TestGopressV2LocksThroughPorts(t *testing.T) {
	result := compileGopressV2(`
import gopress, { Request, Response } from "gopress"
import { Database } from "gode:sqlite"

interface NoteStore {
  all(): string[]
  add(text: string): void
}

class SqliteNotes implements NoteStore {
  private readonly db: Database
  constructor(path: string) {
    this.db = new Database(path)
  }
  all(): string[] {
    return this.db.all<{ text: string }>("SELECT text FROM notes").map((r) => r.text)
  }
  add(text: string): void {
    this.db.run("INSERT INTO notes (text) VALUES (?)", text)
  }
}

class Notes {
  constructor(private readonly store: NoteStore) {}
  list(): string[] {
    return this.store.all()
  }
  save(text: string): void {
    this.store.add(text)
  }
}

const notes = new Notes(new SqliteNotes(":memory:"))
const app = gopress()

app.get("/notes", (req: Request, res: Response) => {
  res.json(notes.list())
})

app.post("/notes", (req: Request, res: Response) => {
  notes.save("x")
  res.sendStatus(201)
})

export default app
`)
	if result.Diagnostics.HasErrors() {
		t.Fatalf("unexpected diagnostics:\n%s", result.Diagnostics.String())
	}
	get := strings.Index(result.Go, `"/notes", gopress.FastRequestOptions{}`)
	post := strings.LastIndex(result.Go, `"/notes"`)
	if get < 0 || post <= get {
		t.Fatalf("routes not found:\n%s", result.Go)
	}
	if !strings.Contains(result.Go[get:post], "godeMu.RLock()") || strings.Contains(result.Go[get:post], "godeMu.Lock()") {
		t.Errorf("the GET handler only queries: it should take the read lock:\n%s", result.Go[get:post])
	}
	if !strings.Contains(result.Go[post:], "godeMu.Lock()") {
		t.Errorf("the POST handler writes: it should take the lock alone:\n%s", result.Go[post:])
	}
}
