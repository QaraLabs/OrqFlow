// Package orqgen generates Go contract types and worker adapters.
package orqgen

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

type Options struct {
	OutDir  string
	Package string
}

func GenerateGo(doc *orqcontract.Document, options Options) error {
	if err := orqcontract.Validate(doc); err != nil {
		return err
	}
	pkg := generatedPackage(doc)
	if _, err := generatedGoPackagePath(doc); err != nil {
		return err
	}
	dir := filepath.Join(options.OutDir, pkg)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	source, err := renderNativeGo(doc, pkg)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "contract.gen.go"), source, 0o644)
}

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
		return "", fmt.Errorf("go generation requires option go_package")
	}
	if path, _, ok := strings.Cut(goPackage, ";"); ok {
		goPackage = strings.TrimSpace(path)
	}
	if goPackage == "" || (!strings.Contains(goPackage, "/") && !strings.Contains(goPackage, ".")) {
		return "", fmt.Errorf("option go_package must include a Go import path")
	}
	return goPackage, nil
}
