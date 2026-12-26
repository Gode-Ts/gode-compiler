package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/compiler"
	"github.com/Gode-Ts/gode-compiler/internal/config"
	"github.com/Gode-Ts/gode-compiler/internal/gen"
	"github.com/Gode-Ts/gode-compiler/internal/npm"
)

const version = "0.1.23"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: godec <check|compile|version> [path] [flags]")
		return 2
	}
	switch args[0] {
	case "version":
		fmt.Fprintf(stdout, "godec %s\n", version)
		return 0
	case "check":
		return runCompileLike(args[1:], stdout, stderr, false)
	case "compile":
		return runCompileLike(args[1:], stdout, stderr, true)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n", args[0])
		return 2
	}
}

func runCompileLike(args []string, stdout, stderr io.Writer, emit bool) int {
	fs := flag.NewFlagSet("godec", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", "", "config path")
	out := fs.String("out", "", "output directory")
	pkg := fs.String("package", "", "Go package name")
	format := fs.String("format", "human", "diagnostic format: human|json")
	emitOnError := fs.Bool("emit-on-error", false, "emit Go even when diagnostics contain errors")
	strict := fs.Bool("strict", true, "enable strict subset validation")
	npmRoot := fs.String("npm-root", "", "directory to resolve npm packages from (default: the config's directory)")
	ssrEngine := fs.String("ssr-engine", os.Getenv("GODE_SSR_ENGINE"), "engine that renders client components on the server: goja|v8 (default: the config's, else goja)")
	flagArgs, positional := splitFlagArgs(args)
	if err := fs.Parse(flagArgs); err != nil {
		return 2
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintf(stderr, "failed to load config: %v\n", err)
		return 2
	}
	cfg = cfg.WithPackage(*pkg).WithOut(*out)
	cfg.EmitOnError = *emitOnError
	cfg.Strict = *strict
	if *ssrEngine != "" {
		cfg.SSREngine = *ssrEngine
	}
	entry := cfg.Entry
	if len(positional) > 0 {
		entry = positional[0]
	}
	// node_modules sits next to gode.json, or above the sources.
	root := entry
	if *cfgPath != "" {
		root = filepath.Dir(*cfgPath)
	} else if info, err := os.Stat(entry); err == nil && !info.IsDir() {
		root = filepath.Dir(entry)
	}
	if *npmRoot != "" {
		root = *npmRoot
	}
	if abs, err := filepath.Abs(root); err == nil {
		cfg.NPMRoot = abs
	}
	if *cfgPath != "" && len(positional) > 0 {
		// A copy of the config's entry (gode builds one): its files'
		// paths are mapped to the original's where they matter.
		orig, errO := filepath.Abs(filepath.Join(filepath.Dir(*cfgPath), cfg.Entry))
		copied, errC := filepath.Abs(positional[0])
		if errO == nil && errC == nil && orig != copied {
			cfg.SourceOrigin, cfg.SourceCopy = orig, copied
		}
	}
	result := compiler.CompileDir(entry, cfg)
	if len(result.Diagnostics) > 0 {
		if *format == "json" {
			fmt.Fprintln(stdout, result.Diagnostics.JSON())
		} else {
			fmt.Fprintln(stdout, result.Diagnostics.String())
		}
	}
	if result.Diagnostics.HasErrors() {
		return 1
	}
	if !emit {
		return 0
	}
	if cfg.Out == "" {
		fmt.Fprintln(stderr, "missing --out")
		return 2
	}
	if err := os.MkdirAll(cfg.Out, 0o755); err != nil {
		fmt.Fprintf(stderr, "failed to create output directory: %v\n", err)
		return 1
	}
	if err := os.WriteFile(filepath.Join(cfg.Out, "gode_gen.go"), []byte(result.Go), 0o644); err != nil {
		fmt.Fprintf(stderr, "failed to write output: %v\n", err)
		return 1
	}
	// Those of an earlier build go when this one has none.
	for name := range gen.GoroutineFiles("\nvar godeCurG func() uintptr\n", "main") {
		if _, ok := result.GoFiles[name]; !ok {
			os.Remove(filepath.Join(cfg.Out, name))
		}
	}
	for name, src := range result.GoFiles {
		if err := os.WriteFile(filepath.Join(cfg.Out, name), []byte(src), 0o644); err != nil {
			fmt.Fprintf(stderr, "failed to write output: %v\n", err)
			return 1
		}
	}
	if result.Metadata != "" {
		if err := os.WriteFile(filepath.Join(cfg.Out, "gode_routes.json"), []byte(result.Metadata), 0o644); err != nil {
			fmt.Fprintf(stderr, "failed to write route metadata: %v\n", err)
			return 1
		}
	}
	if len(result.Client) > 0 {
		ssr, browser, err := npm.ClientBundlesWith(result.Client, result.ClientActions, cfg.NPMRoot, npm.ClientOptions{SourceDir: cfg.SourceDir})
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		for name, b := range map[string][]byte{gen.ClientSSR: ssr, gen.ClientJS: browser} {
			if err := os.WriteFile(filepath.Join(cfg.Out, name), b, 0o644); err != nil {
				fmt.Fprintf(stderr, "failed to write the client bundle: %v\n", err)
				return 1
			}
		}
	}
	if len(result.NPMModules) == 0 && len(result.GoRequires) > 0 {
		// Go modules the generated code needs, as the npm manifest lists
		// them.
		b, _ := json.MarshalIndent(npm.Manifest{Modules: []string{}, Require: result.GoRequires}, "", "  ")
		if err := os.WriteFile(filepath.Join(cfg.Out, "gode_npm.json"), append(b, '\n'), 0o644); err != nil {
			fmt.Fprintf(stderr, "failed to write the module manifest: %v\n", err)
			return 1
		}
	}
	if len(result.NPMModules) > 0 {
		bundle, err := npm.Bundle(result.NPMModules, cfg.NPMRoot, gen.NPMGlobal, result.NPMPaths...)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if err := os.WriteFile(filepath.Join(cfg.Out, gen.NPMBundle), bundle, 0o644); err != nil {
			fmt.Fprintf(stderr, "failed to write npm bundle: %v\n", err)
			return 1
		}
		manifest := npm.ManifestJSON(result.NPMModules)
		if len(result.GoRequires) > 0 {
			var m npm.Manifest
			_ = json.Unmarshal(manifest, &m)
			for k, v := range result.GoRequires {
				m.Require[k] = v
			}
			b, _ := json.MarshalIndent(m, "", "  ")
			manifest = append(b, '\n')
		}
		if err := os.WriteFile(filepath.Join(cfg.Out, "gode_npm.json"), manifest, 0o644); err != nil {
			fmt.Fprintf(stderr, "failed to write npm manifest: %v\n", err)
			return 1
		}
	}
	return 0
}

func splitFlagArgs(args []string) ([]string, []string) {
	boolFlags := map[string]bool{
		"--emit-on-error": true,
		"--strict":        true,
	}
	var flags []string
	var positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") {
			positional = append(positional, arg)
			continue
		}
		flags = append(flags, arg)
		name := arg
		if idx := strings.Index(arg, "="); idx >= 0 {
			name = arg[:idx]
		}
		if boolFlags[name] || strings.Contains(arg, "=") {
			continue
		}
		if i+1 < len(args) {
			flags = append(flags, args[i+1])
			i++
		}
	}
	return flags, positional
}
