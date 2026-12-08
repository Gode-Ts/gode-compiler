// Package jsregex runs JavaScript regular expressions on Go's regexp: it
// translates their syntax and says what Go cannot run.
package jsregex

import (
	_ "embed"
	"errors"
	"regexp"
)

// Source is translate.go, which programs get as a helper.
//
//go:embed translate.go
var Source string

// BacktrackSource is backtrack.go, the matcher programs get for the
// patterns Go's regexp cannot run.
//
//go:embed backtrack.go
var BacktrackSource string

// Info is what translating a pattern learns about it.
type Info = godeRxInfo

// Translate turns a JavaScript pattern and its flags into Go regexp syntax.
func Translate(pattern, flags string) (Info, error) {
	return godeRxTranslate(pattern, flags)
}

// Compile checks a pattern and returns the number of its capturing
// groups and their names (SubexpNames); the error says why it cannot run.
func Compile(pattern, flags string) (int, []string, error) {
	info, err := Translate(pattern, flags)
	if errors.Is(err, godeRxErrBacktrack) {
		bt, err := godeRxParseBT(pattern, flags)
		if err != nil {
			return 0, nil, err
		}
		return bt.groups, bt.names, nil
	}
	if err != nil {
		return 0, nil, err
	}
	re, err := regexp.Compile(info.Go)
	if err != nil {
		return 0, nil, err
	}
	return re.NumSubexp(), re.SubexpNames(), nil
}
