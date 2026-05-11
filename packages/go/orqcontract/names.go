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

func KebabName(name string) string {
	name = strings.TrimSpace(name)
	var out strings.Builder
	previousDash := false
	for i, r := range name {
		if r == '_' || r == '-' || r == '.' || r == '/' {
			if out.Len() > 0 && !previousDash {
				out.WriteByte('-')
				previousDash = true
			}
			continue
		}
		if i > 0 && unicode.IsUpper(r) && out.Len() > 0 && !previousDash {
			out.WriteByte('-')
		}
		out.WriteRune(unicode.ToLower(r))
		previousDash = false
	}
	return strings.Trim(out.String(), "-")
}

func SplitQualifiedName(name string) (string, string, bool) {
	for index, r := range name {
		if r == '.' {
			if index == 0 || index == len(name)-1 {
				return "", "", false
			}
			return name[:index], name[index+1:], true
		}
	}
	return "", "", false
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
