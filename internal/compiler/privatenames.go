package compiler

import (
	"fmt"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// privateClashes names apart the top-level names the program's files keep
// to themselves: each file is a module of its own, so two may each declare
// a function getSecret they do not export, but the program's names are one
// namespace. A file's own getSecret is renamed in it to getSecret__2,
// which messages show as getSecret; the file that exports the name, else
// the first that declares it, keeps it. A name two files export stays, an
// error the checker reports. It returns the new names by the old.
func privateClashes(files []*syntax.File) map[string]string {
	type decl struct {
		file     int
		exported bool
	}
	decls := map[string][]decl{}
	var order []string
	all := map[string]bool{}
	for i, f := range files {
		if strings.HasSuffix(f.Path, ".d.ts") {
			continue
		}
		exported := exportedNames(f)
		for n := range topNames(f) {
			all[n] = true
			if decls[n] == nil {
				order = append(order, n)
			}
			decls[n] = append(decls[n], decl{i, exported[n]})
		}
	}
	original := map[string]string{}
	renames := make([]map[string]string, len(files))
	for _, n := range order {
		ds := decls[n]
		if len(ds) < 2 {
			continue
		}
		keep := ds[0].file
		for _, d := range ds {
			if d.exported {
				keep = d.file
				break
			}
		}
		k := 2
		for _, d := range ds {
			if d.file == keep || d.exported {
				continue
			}
			g := fmt.Sprintf("%s__%d", n, k)
			for all[g] {
				k++
				g = fmt.Sprintf("%s__%d", n, k)
			}
			k++
			all[g] = true
			original[g] = n
			if renames[d.file] == nil {
				renames[d.file] = map[string]string{}
			}
			renames[d.file][n] = g
		}
	}
	for i, names := range renames {
		if names != nil {
			renameWith(files[i], names)
		}
	}
	return original
}

// exportedNames are the names f exports of those it declares, export
// default x and export { x } among them.
func exportedNames(f *syntax.File) map[string]bool {
	names := map[string]bool{}
	if f.DefaultExport != "" {
		names[f.DefaultExport] = true
	}
	for _, fd := range f.Funcs {
		if fd.Exported {
			names[fd.Name] = true
		}
	}
	for _, td := range f.Types {
		if td.Exported {
			names[td.Name] = true
		}
	}
	for _, cd := range f.Classes {
		if cd.Exported {
			names[cd.Name] = true
		}
	}
	for _, ed := range f.Enums {
		if ed.Exported {
			names[ed.Name] = true
		}
	}
	for _, s := range f.Stmts {
		if v, ok := s.(*syntax.VarStmt); ok && v.Exported {
			names[v.Name] = true
			for _, n := range v.Names {
				names[n] = true
			}
		}
	}
	for _, re := range f.ReExports {
		if re.Source == "" {
			for _, n := range re.Names {
				names[n] = true
			}
		}
	}
	return names
}
