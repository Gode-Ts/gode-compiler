package compiler_test

import (
	"strings"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/compiler"
	"github.com/Gode-Ts/gode-compiler/internal/config"
)

func TestArithmeticKeepsTypeScriptSemantics(t *testing.T) {
	src := []byte(`
export function grouped(a: number, b: number, c: number): number {
  return (a + b) * c
}

export function rightGrouped(a: number, b: number, c: number): number {
  return a - (b - c)
}

export function half(): number {
  return 7 / 2
}

export function groupedHalf(): number {
  return (1 + 2) * 3 / (1 + 1)
}

export function plain(a: number, b: number, c: number): number {
  return a + b * c
}
`)
	result := compiler.CompileFile("input.ts", src, config.Default().WithPackage("api"))
	if result.Diagnostics.HasErrors() {
		t.Fatalf("unexpected diagnostics:\n%s", result.Diagnostics.String())
	}
	for _, want := range []string{
		"return (a + b) * c",
		"return a - (b - c)",
		"return float64(7) / 2",
		"return float64((1+2)*3) / (1 + 1)",
		"return a + b*c",
	} {
		if !strings.Contains(result.Go, want) {
			t.Fatalf("generated Go missing %q:\n%s", want, result.Go)
		}
	}
}
