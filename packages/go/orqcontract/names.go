package orqcontract

import (
	"strings"
	"unicode"
)

func ExportName(name string) string {
	parts := splitName(name)
	for i, part := range parts {
		if part == "" {
			continue
		}
		runes := []rune(part)
		runes[0] = unicode.ToUpper(runes[0])
		parts[i] = string(runes)
	}
	return strings.Join(parts, "")
}

func UnexportName(name string) string {
	exported := ExportName(name)
	if exported == "" {
		return ""
	}
	runes := []rune(exported)
	runes[0] = unicode.ToLower(runes[0])
	return string(runes)
}

func PackageName(name string) string {
	parts := splitName(name)
	if len(parts) == 0 {
		return "contract"
	}
	var b strings.Builder
	for _, part := range parts {
		for _, r := range part {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(unicode.ToLower(r))
			}
		}
	}
	if b.Len() == 0 {
		return "contract"
	}
	return b.String()
}

func splitName(name string) []string {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	fields := strings.FieldsFunc(name, func(r rune) bool {
		return r == '_' || r == '-' || r == '.' || r == '/'
	})
	if len(fields) > 1 {
		return fields
	}
	return []string{name}
}
