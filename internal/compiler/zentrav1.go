package compiler

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
)

// zentraV1 reports whether the @zentra-os/decorators package in dir is
// Zentra 1.x's: a module's persistence is registered by @zentra-os/db's
// registerModulePersistence, not by the package's own persistence.ts, and
// @Audited takes no command or output selection.
func zentraV1(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "src", "persistence.ts"))
	return os.IsNotExist(err)
}

// zentraV1Edits are what gode's files of @zentra-os/decorators, written for
// Zentra 2, are changed by for Zentra 1, by file.
var zentraV1Edits = map[string][][2]string{
	"src/decorators.ts": {
		{"  AuditFieldSelection,\n", ""},
		{"  readonly command?: AuditFieldSelection\n  readonly output?: AuditFieldSelection\n", ""},
		{"      command: options?.command,\n      output: options?.output,\n", ""},
		{`import { registerZentraModulePersistence } from "./persistence"`, `import { registerModulePersistence as registerZentraModulePersistence } from "@zentra-os/db/module-persistence"`},
	},
	"src/handler-runtime.ts": {
		{`import type { AuditedMetadata, AuditFieldSelection } from "./interfaces"`, "import type { AuditedMetadata } from \"./interfaces\"\n\ntype AuditFieldSelection = { readonly include: readonly string[] } | { readonly exclude: readonly string[] }"},
		{"godeSelectFields(godeExtractPrimitives(input), meta.command)", "godeSelectFields(godeExtractPrimitives(input), undefined)"},
		{"meta.output && outputRecord ? godeSelectFields(outputRecord, meta.output) : output", "output"},
	},
	"src/module-registry-factory.ts": {
		{`import { registerZentraModulePersistence } from "./persistence"`, `import { registerModulePersistence as registerZentraModulePersistence } from "@zentra-os/db/module-persistence"`},
	},
}

// zentraV1Source is src, gode's file rel of @zentra-os/decorators, as
// Zentra 1 needs it; an error names an edit whose text src lacks.
func zentraV1Source(rel string, src []byte) ([]byte, error) {
	for _, e := range zentraV1Edits[rel] {
		if bytes.Count(src, []byte(e[0])) != 1 {
			return src, fmt.Errorf("%s: %q is not in it once", rel, e[0])
		}
		src = bytes.Replace(src, []byte(e[0]), []byte(e[1]), 1)
	}
	return src, nil
}
