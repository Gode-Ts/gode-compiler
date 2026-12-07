package v8math

import "embed"

// Source holds the Go source of the port, which the compiler copies into
// the programs it writes: see gen's Math helpers.
//
//go:embed fdlibm.go pow.go
var Source embed.FS
