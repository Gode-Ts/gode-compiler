package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Gode-Ts/gode-compiler/internal/diagnostics"
	"github.com/Gode-Ts/gode-compiler/internal/prisma"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// A Prisma client that `prisma generate` wrote (index.js and index.d.ts,
// with the schema.prisma beside them) is compiled from its schema: gode
// writes its TypeScript (internal/prisma), a file of the program beside
// the generated one, and a file that imports it reads the names it
// declares, which start with prisma.Prefix.

// PrismaClientFile is the name of the file gode writes for a client.
const PrismaClientFile = "gode_prisma_client.ts"

type prismaClient struct {
	path   string
	src    []byte
	schema *prisma.Schema
	err    error
}

var prismaClients sync.Map // directory → *prismaClient

// prismaClientDir is the directory of the generated client base names (a
// relative import's path), "" if it is not one.
func prismaClientDir(base string) string {
	for _, dir := range []string{base, filepath.Dir(base)} {
		if dir != base {
			switch strings.TrimSuffix(filepath.Base(base), filepath.Ext(base)) {
			case "index", "default", "client", "edge", "wasm":
			default:
				continue
			}
		}
		if st, err := os.Stat(filepath.Join(dir, "schema.prisma")); err != nil || st.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "index.d.ts")); err != nil {
			continue
		}
		return dir
	}
	return ""
}

// prismaClientOf is gode's client of the generated one in dir.
func prismaClientOf(dir string) *prismaClient {
	if pc, ok := prismaClients.Load(dir); ok {
		return pc.(*prismaClient)
	}
	pc := &prismaClient{path: filepath.Join(dir, PrismaClientFile)}
	src, err := os.ReadFile(filepath.Join(dir, "schema.prisma"))
	if err == nil {
		pc.schema, err = prisma.Parse(string(src))
	}
	if err != nil {
		pc.err = err
	} else {
		pc.src = []byte(prisma.Client(pc.schema))
	}
	got, _ := prismaClients.LoadOrStore(dir, pc)
	return got.(*prismaClient)
}

// prismaVirtual is the client gode writes at path, if it is one.
func prismaVirtual(path string) *prismaClient {
	if filepath.Base(path) != PrismaClientFile {
		return nil
	}
	if pc, ok := prismaClients.Load(filepath.Dir(path)); ok {
		return pc.(*prismaClient)
	}
	return nil
}

// parsePrismaClient parses the client's file, its delegates and payload
// types marked with the schema.
func parsePrismaClient(pc *prismaClient) (*syntax.File, diagnostics.List) {
	f, diags := syntax.Parse(pc.path, pc.src)
	if f == nil {
		return nil, diags
	}
	for _, cd := range f.Classes {
		if strings.HasPrefix(cd.Name, prisma.Prefix) && strings.HasSuffix(cd.Name, "Delegate") {
			cd.SetPrisma(pc.schema)
		}
	}
	for _, td := range f.Types {
		if strings.HasPrefix(td.Name, prisma.Prefix) && strings.HasSuffix(td.Name, "GetPayload") {
			td.SetPrisma(pc.schema)
		}
	}
	return f, diags
}

// prismaImports makes f's imports of generated Prisma clients imports of
// gode's: of the file it writes, by the names it declares. It gives the
// clients f imports.
func prismaImports(f *syntax.File) ([]*prismaClient, diagnostics.List) {
	var out []*prismaClient
	var diags diagnostics.List
	rename := map[string]string{}
	var extra []*syntax.Import
	for _, imp := range f.Imports {
		if !relativeSource(imp.Source) {
			continue
		}
		dir := prismaClientDir(filepath.Join(filepath.Dir(f.Path), imp.Source))
		if dir == "" {
			continue
		}
		pc := prismaClientOf(dir)
		if pc.err != nil {
			diags = append(diags, diagnostics.Errorf(f.Path, diagnostics.Position{Line: imp.Pos.Line, Column: imp.Pos.Col}, "GODE_BIND_003", "the Prisma schema of %s does not read: %v", dir, pc.err))
			continue
		}
		out = append(out, pc)
		rel, err := filepath.Rel(filepath.Dir(f.Path), pc.path)
		if err != nil {
			continue
		}
		rel = filepath.ToSlash(rel)
		if !strings.HasPrefix(rel, ".") {
			rel = "./" + rel
		}
		imp.Source = rel
		if imp.Namespace != "" {
			syntax.RewriteNamespace(f, imp, func(n string) string { return prisma.Prefix + n })
			continue
		}
		var names []string
		for i, n := range imp.Names {
			local := n
			if i < len(imp.Locals) && imp.Locals[i] != "" {
				local = imp.Locals[i]
			}
			if n == "Prisma" || n == "$Enums" {
				// The namespace: Prisma.sql, Prisma.TransactionClient.
				extra = append(extra, &syntax.Import{Pos: imp.Pos, Source: rel, Namespace: local, TypeOnly: imp.TypeOnly})
				continue
			}
			rename[local] = prisma.Prefix + n
			names = append(names, prisma.Prefix+n)
		}
		imp.Names, imp.Locals = names, nil
	}
	for _, ns := range extra {
		f.Imports = append(f.Imports, ns)
		syntax.RewriteNamespace(f, ns, func(n string) string { return prisma.Prefix + n })
	}
	if len(rename) > 0 {
		imports := f.Imports
		f.Imports = nil
		renameWith(f, rename)
		f.Imports = imports
		// export type { PrismaClient } of the import: gode's, exported
		// by the name the file's importers read.
		for _, re := range f.ReExports {
			if re.Source != "" {
				continue
			}
			for i, n := range re.Names {
				if p, ok := rename[n]; ok {
					re.Names[i] = p
				}
			}
		}
	}
	return out, diags
}

// prismaPassedOn makes the program's imports of a Prisma client's names
// from a file that exports them as it imports them (export type {
// PrismaClient }, as a unit of work does) imports of the client's: the
// program's files share their names. It follows files that pass them on
// again.
func prismaPassedOn(files []*syntax.File) {
	byPath := map[string]*syntax.File{}
	for _, f := range files {
		if f != nil {
			byPath[f.Path] = f
		}
	}
	type passed struct{ name, client string }
	// exported[path][as] is the client's name a file exports as as, and
	// the client's file.
	exported := map[string]map[string]passed{}
	clientOf := func(f *syntax.File, name string) string {
		for _, imp := range f.Imports {
			if filepath.Base(imp.Source) != PrismaClientFile {
				continue
			}
			for _, n := range imp.Names {
				if n == name {
					return filepath.Join(filepath.Dir(f.Path), imp.Source)
				}
			}
		}
		return ""
	}
	note := func(f *syntax.File) bool {
		changed := false
		for _, re := range f.ReExports {
			if re.Source != "" {
				continue
			}
			for i, n := range re.Names {
				if !strings.HasPrefix(n, prisma.Prefix) {
					continue
				}
				client := clientOf(f, n)
				if client == "" {
					continue
				}
				if exported[f.Path] == nil {
					exported[f.Path] = map[string]passed{}
				}
				if _, ok := exported[f.Path][re.As[i]]; !ok {
					exported[f.Path][re.As[i]] = passed{n, client}
					changed = true
				}
			}
		}
		return changed
	}
	for _, f := range files {
		if f != nil {
			note(f)
		}
	}
	for round := 0; round < 8 && len(exported) > 0; round++ {
		changed := false
		for _, f := range files {
			if f == nil {
				continue
			}
			rename := map[string]string{}
			var added []*syntax.Import
			for _, imp := range f.Imports {
				target := resolveImport(f.Path, imp.Source, "", byPath)
				if target == nil || exported[target.Path] == nil {
					continue
				}
				var keepNames, keepLocals []string
				for i, n := range imp.Names {
					local := n
					if i < len(imp.Locals) && imp.Locals[i] != "" {
						local = imp.Locals[i]
					}
					p, ok := exported[target.Path][n]
					if !ok {
						keepNames = append(keepNames, n)
						keepLocals = append(keepLocals, local)
						continue
					}
					rel, err := filepath.Rel(filepath.Dir(f.Path), p.client)
					if err != nil {
						keepNames = append(keepNames, n)
						keepLocals = append(keepLocals, local)
						continue
					}
					rel = filepath.ToSlash(rel)
					if !strings.HasPrefix(rel, ".") {
						rel = "./" + rel
					}
					added = append(added, &syntax.Import{Pos: imp.Pos, Source: rel, Names: []string{p.name}, TypeOnly: true})
					rename[local] = p.name
				}
				if len(keepNames) != len(imp.Names) {
					imp.Names, imp.Locals = keepNames, keepLocals
				}
			}
			if len(rename) == 0 {
				continue
			}
			imports := f.Imports
			f.Imports = nil
			renameWith(f, rename)
			f.Imports = append(imports, added...)
			for _, re := range f.ReExports {
				if re.Source != "" {
					continue
				}
				for i, n := range re.Names {
					if p, ok := rename[n]; ok {
						re.Names[i] = p
					}
				}
			}
			if note(f) {
				changed = true
			}
		}
		if !changed {
			break
		}
	}
}

// prismaProgramFiles rewrites the program's imports of Prisma clients,
// and adds gode's clients to its files.
func prismaProgramFiles(files []*syntax.File) ([]*syntax.File, diagnostics.List) {
	var diags diagnostics.List
	added := map[string]bool{}
	for _, f := range files {
		if f != nil {
			added[f.Path] = true
		}
	}
	n := len(files)
	for i := 0; i < n; i++ {
		f := files[i]
		if f == nil {
			continue
		}
		pcs, ds := prismaImports(f)
		diags = append(diags, ds...)
		for _, pc := range pcs {
			if added[pc.path] {
				continue
			}
			added[pc.path] = true
			cf, ds := parsePrismaClient(pc)
			diags = append(diags, ds...)
			if cf != nil {
				files = append(files, cf)
			}
		}
	}
	prismaPassedOn(files)
	return files, diags
}
