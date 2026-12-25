package gen

import "strings"

// GoroutineFiles are the files, by name, that a program whose generated
// Go (src, of package pkg) has godeCurG builds with next to it: on
// amd64 and arm64 they read the running goroutine in assembly, so a wait
// whose context lost the lock can let go of the one its goroutine holds.
// Elsewhere, and without them, the program goes on without it: such a
// wait keeps the lock, as it did before.
func GoroutineFiles(src, pkg string) map[string]string {
	if !strings.Contains(src, "\nvar godeCurG func() uintptr\n") {
		return nil
	}
	return map[string]string{
		"gode_goroutine.go": `//go:build amd64 || arm64

package ` + pkg + `

// godeGetg is the running goroutine's g: where it is does not change
// while the goroutine runs, and no other running goroutine has it.
func godeGetg() uintptr

func init() { godeCurG = godeGetg }
`,
		"gode_goroutine_amd64.s": `#include "textflag.h"

// func godeGetg() uintptr
TEXT ·godeGetg(SB),NOSPLIT,$0-8
	MOVQ (TLS), R8
	MOVQ R8, ret+0(FP)
	RET
`,
		"gode_goroutine_arm64.s": `#include "textflag.h"

// func godeGetg() uintptr
TEXT ·godeGetg(SB),NOSPLIT,$0-8
	MOVD g, R8
	MOVD R8, ret+0(FP)
	RET
`,
	}
}
