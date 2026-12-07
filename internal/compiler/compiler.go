package compiler

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/config"
	"github.com/Gode-Ts/gode-compiler/internal/diagnostics"
	"github.com/Gode-Ts/gode-compiler/internal/gen"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

type Result struct {
	Go          string
	Metadata    string
	Diagnostics diagnostics.List
	// NPMModules are the npm packages the program imports; the generated
	// Go embeds them bundled as gen.NPMBundle.
	NPMModules []string
}

func CompileFile(path string, src []byte, cfg config.Config) Result {
	if isGopressSource(src, cfg) && cfg.Compiler == "legacy" {
		return CompileGopress(path, src, cfg)
	}
	return compileTyped([]sourceFile{{path, src}}, cfg)
}

func CompileDir(path string, cfg config.Config) Result {
	files, err := collectTSFiles(path)
	if err != nil {
		return Result{Diagnostics: diagnostics.List{diagnostics.Errorf(path, diagnostics.Position{Line: 1, Column: 1}, "GODE_PARSE_001", "%s", err)}}
	}
	var sources []sourceFile
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			return Result{Diagnostics: diagnostics.List{diagnostics.Errorf(file, diagnostics.Position{Line: 1, Column: 1}, "GODE_PARSE_001", "%s", err)}}
		}
		sources = append(sources, sourceFile{file, src})
	}
	if cfg.Framework == "gopress" && cfg.Compiler == "legacy" {
		var combined []byte
		for _, f := range sources {
			combined = append(combined, f.src...)
			combined = append(combined, '\n')
		}
		return CompileGopress(path, combined, cfg)
	}
	return compileTyped(sources, cfg)
}

type sourceFile struct {
	path string
	src  []byte
}

// compileTyped runs the typed pipeline: parse every file, check them as one
// package, and generate Go.
func compileTyped(sources []sourceFile, cfg config.Config) (result Result) {
	var files []*syntax.File
	for _, f := range sources {
		file, diags := syntax.Parse(f.path, f.src)
		result.Diagnostics = append(result.Diagnostics, diags...)
		files = append(files, file)
	}
	if result.Diagnostics.HasErrors() {
		return result
	}
	info, diags := check.Check(files, check.Gopress{})
	result.Diagnostics = append(result.Diagnostics, diags...)
	if diags.HasErrors() && !cfg.EmitOnError {
		return result
	}
	defer func() {
		// After type errors the generator may meet invalid types; with
		// --emit-on-error it emits what it can. Otherwise a panic is a
		// compiler bug, reported as such.
		if r := recover(); r != nil {
			result.Go = ""
			if !result.Diagnostics.HasErrors() {
				pos := diagnostics.Position{Line: 1, Column: 1}
				result.Diagnostics = append(result.Diagnostics, diagnostics.Errorf(sources[0].path, pos, "GODE_CODEGEN_001", "internal compiler error: %v", r))
			}
		}
	}()
	goSrc, err := gen.Generate(files, info, gen.Options{Package: cfg.Package})
	if err != nil {
		pos := diagnostics.Position{Line: 1, Column: 1}
		result.Diagnostics = append(result.Diagnostics, diagnostics.Errorf(sources[0].path, pos, "GODE_CODEGEN_001", "internal compiler error: %v", err))
		return result
	}
	result.Go = goSrc
	result.NPMModules = info.NPMModules
	if _, ok := info.Lib.(*check.GopressLib); ok {
		result.Metadata = typedRouteMetadata(files, info)
	}
	return result
}

func collectTSFiles(root string) ([]string, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return []string{root}, nil
	}
	var files []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == "node_modules" || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, ".ts") {
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)
	return files, err
}
