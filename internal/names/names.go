package names

import (
	"strings"
	"unicode"
)

var initialisms = map[string]string{
	"id":   "ID",
	"url":  "URL",
	"api":  "API",
	"http": "HTTP",
	"json": "JSON",
	"sql":  "SQL",
	"ip":   "IP",
}

func Exported(name string) string {
	parts := splitIdentifier(name)
	for i, part := range parts {
		lower := strings.ToLower(part)
		if initialism, ok := initialisms[lower]; ok {
			parts[i] = initialism
			continue
		}
		parts[i] = strings.ToUpper(part[:1]) + part[1:]
	}
	return strings.Join(parts, "")
}

func Local(name string) string {
	if name == "" {
		return name
	}
	return strings.ToLower(name[:1]) + name[1:]
}

func splitIdentifier(name string) []string {
	// ~standard, data-id: Go names have letters and digits only.
	notIdent := func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }
	if strings.IndexFunc(name, notIdent) >= 0 {
		raw := strings.FieldsFunc(name, notIdent)
		parts := raw[:0]
		for _, part := range raw {
			if part != "" {
				parts = append(parts, part)
			}
		}
		if len(parts) > 0 {
			return parts
		}
	}
	return []string{name}
}
