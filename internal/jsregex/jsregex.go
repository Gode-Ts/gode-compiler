// Package jsregex runs JavaScript regular expressions on Go's regexp: it
// translates their syntax and says what Go cannot run.
package jsregex

import (
	_ "embed"
	"regexp"
)

// Source is translate.go, which programs get as a helper.
//
//go:embed translate.go
var Source string

// Info is what translating a pattern learns about it.
type Info = godeRxInfo

// Translate turns a JavaScript pattern and its flags into Go regexp syntax.
func Translate(pattern, flags string) (Info, error) {
	return godeRxTranslate(pattern, flags)
}

// Compile translates and compiles a pattern; the error says why Go cannot
// run it.
func Compile(pattern, flags string) (*regexp.Regexp, Info, error) {
	info, err := Translate(pattern, flags)
	if err != nil {
		return nil, info, err
	}
	re, err := regexp.Compile(info.Go)
	return re, info, err
}
