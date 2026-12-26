package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	Entry       string `json:"entry"`
	Out         string `json:"out"`
	Package     string `json:"package"`
	ModuleMode  string `json:"moduleMode"`
	JSONTags    bool   `json:"jsonTags"`
	NumberMode  string `json:"numberMode"`
	Strict      bool   `json:"strict"`
	EmitOnError bool   `json:"emitOnError"`
	Framework   string `json:"framework"`
	// Compiler selects the gopress compiler: "legacy" uses the original
	// single-pass compiler; anything else ("v2", or empty) the typed
	// pipeline.
	Compiler string `json:"compiler"`
	// SSREngine is the JavaScript engine that renders client components
	// on the server: "goja" (or empty), of Go, or "v8", by cgo, many times
	// faster, of a C++ compiler at build time. GODE_SSR_ENGINE and godec's
	// -ssr-engine set it too.
	SSREngine string `json:"ssrEngine"`
	// NPMRoot is where node_modules is looked for, upwards; godec sets it
	// to the config's directory. The sources' directory is tried too.
	NPMRoot string `json:"-"`
	// Sources are the directories of packages' TypeScript sources, by
	// name: an installed package that has only JavaScript (a registry's
	// build) is compiled from them, as a package linked from another
	// checkout. A name "@scope/*" gives a directory with a "*" in it, the
	// rest of the name: {"@zentra-os/*": "../zentra/packages/*"}.
	// Relative directories are the config's.
	Sources map[string]string `json:"sources"`
	// SourceOrigin is the directory the sources compiled were copied
	// from, "" if they are the config's own: gode builds a copy of the
	// entry, and a stylesheet's paths (Tailwind's @source "../..") are
	// of the original. Sources is the directory compiled.
	SourceOrigin string `json:"-"`
	SourceCopy   string `json:"-"`
}

// Origin is path, a file of the sources compiled, as the original's: its
// path in SourceOrigin when the sources are a copy and it is there.
func (c Config) Origin(path string) string {
	if c.SourceOrigin == "" || c.SourceCopy == "" {
		return path
	}
	rel, err := filepath.Rel(c.SourceCopy, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return path
	}
	orig := filepath.Join(c.SourceOrigin, rel)
	if _, err := os.Stat(orig); err != nil {
		return path
	}
	return orig
}

// SourceDir is the directory of the TypeScript sources Sources gives for
// the package name, "" if none: the name's own, or that of the longest
// "@scope/*" with a directory for it. Relative ones are NPMRoot's.
func (c Config) SourceDir(name string) string {
	abs := func(dir string) string {
		if !filepath.IsAbs(dir) && c.NPMRoot != "" {
			dir = filepath.Join(c.NPMRoot, dir)
		}
		return dir
	}
	if dir := c.Sources[name]; dir != "" {
		return abs(dir)
	}
	best, bestLen := "", -1
	for pattern, d := range c.Sources {
		prefix, ok := strings.CutSuffix(pattern, "*")
		if !ok || !strings.HasPrefix(name, prefix) || name == prefix || len(prefix) <= bestLen {
			continue
		}
		dir := abs(strings.ReplaceAll(d, "*", strings.TrimPrefix(name, prefix)))
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			best, bestLen = dir, len(prefix)
		}
	}
	return best
}

func Default() Config {
	return Config{
		Entry:      "./src",
		Out:        "./gen",
		Package:    "api",
		ModuleMode: "single-package",
		JSONTags:   true,
		NumberMode: "float64",
		Strict:     true,
	}
}

func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func (c Config) WithPackage(name string) Config {
	if name != "" {
		c.Package = name
	}
	return c
}

func (c Config) WithOut(out string) Config {
	if out != "" {
		c.Out = out
	}
	return c
}

func (c Config) WithCompiler(compiler string) Config {
	if compiler != "" {
		c.Compiler = compiler
	}
	return c
}

func (c Config) WithFramework(framework string) Config {
	if framework != "" {
		c.Framework = framework
	}
	return c
}
