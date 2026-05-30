package orqgen

import (
	"fmt"
	"strings"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

func generatedPackage(doc *orqcontract.Document) string {
	goPackage := doc.Options["go_package"]
	if goPackage != "" {
		if _, pkg, ok := strings.Cut(goPackage, ";"); ok && strings.TrimSpace(pkg) != "" {
			return orqcontract.PackageName(pkg)
		}
		parts := strings.Split(strings.TrimSuffix(goPackage, "/"), "/")
		return orqcontract.PackageName(parts[len(parts)-1])
	}
	parts := strings.Split(doc.Package, ".")
	return orqcontract.PackageName(parts[len(parts)-1])
}

func generatedGoPackagePath(doc *orqcontract.Document) (string, error) {
	goPackage := strings.TrimSpace(doc.Options["go_package"])
	if goPackage == "" {
		return "", fmt.Errorf("Go transport generation requires option go_package")
	}
	if path, _, ok := strings.Cut(goPackage, ";"); ok {
		goPackage = strings.TrimSpace(path)
	}
	if goPackage == "" || (!strings.Contains(goPackage, "/") && !strings.Contains(goPackage, ".")) {
		return "", fmt.Errorf("option go_package must include a Go import path")
	}
	return goPackage, nil
}

func receiverMethodName(receiver orqcontract.Receiver) string {
	name := orqcontract.ExportName(receiver.Name)
	name = strings.TrimSuffix(name, "Receiver")
	if name == "" {
		return "Receive"
	}
	return name
}

func receiverServiceName(doc *orqcontract.Document) string {
	parts := strings.Split(doc.Package, ".")
	for i := len(parts) - 1; i >= 0; i-- {
		part := strings.TrimSpace(parts[i])
		if part == "" || isVersionSegment(part) {
			continue
		}
		return orqcontract.ExportName(part) + "ReceiverService"
	}
	return "OrqReceiverService"
}

func taskServiceName(doc *orqcontract.Document) string {
	parts := strings.Split(doc.Package, ".")
	for i := len(parts) - 1; i >= 0; i-- {
		part := strings.TrimSpace(parts[i])
		if part == "" || isVersionSegment(part) {
			continue
		}
		return orqcontract.ExportName(part) + "TaskService"
	}
	return "OrqTaskService"
}

func taskCompletionTypeName(task orqcontract.Task) string {
	return orqcontract.ExportName(task.Name) + "TaskCompletion"
}

func taskCompletionMethodName(task orqcontract.Task) string {
	return "Complete" + orqcontract.ExportName(task.Name) + "Task"
}

func taskCompletionHandlerName(task orqcontract.Task) string {
	return orqcontract.ExportName(task.Name) + "TaskCompleter"
}

func isVersionSegment(value string) bool {
	if len(value) < 2 || value[0] != 'v' {
		return false
	}
	for _, r := range value[1:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func protoFieldName(name string) string {
	return strings.ReplaceAll(orqcontract.KebabName(name), "-", "_")
}

func protoGoFieldName(name string) string {
	return orqcontract.ExportName(protoFieldName(name))
}

func protoEnumPrefix(name string) string {
	return strings.ToUpper(strings.ReplaceAll(orqcontract.KebabName(name), "-", "_"))
}

func protoEnumValueName(name string) string {
	return strings.ToUpper(strings.ReplaceAll(orqcontract.KebabName(name), "-", "_"))
}
