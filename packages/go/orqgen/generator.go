// Package orqgen generates transport code from OrqFlow contracts.
package orqgen

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

type Options struct {
	OutDir string
}

type outputLayout struct {
	packageName    string
	nativeDir      string
	rpcDir         string
	rpcImportPath  string
	rpcPackageName string
	gatewayPath    string
}

func GenerateGo(doc *orqcontract.Document, options Options) error {
	if err := orqcontract.Validate(doc); err != nil {
		return err
	}

	layout, err := prepareOutputLayout(doc, options)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(layout.rpcDir, 0o755); err != nil {
		return err
	}
	if err := renderProtoTransport(doc, layout); err != nil {
		return err
	}
	if err := runProtoc(layout.rpcDir, layout.gatewayPath); err != nil {
		return err
	}
	source, err := renderNativeGo(doc, layout.packageName, layout.rpcImportPath)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(layout.nativeDir, "contract.gen.go"), source, 0o644)
}

func prepareOutputLayout(doc *orqcontract.Document, options Options) (outputLayout, error) {
	pkg := generatedPackage(doc)
	goPackagePath, err := generatedGoPackagePath(doc)
	if err != nil {
		return outputLayout{}, err
	}
	dir := filepath.Join(options.OutDir, pkg)
	rpcImportPath := strings.TrimRight(goPackagePath, "/") + "/rpc"
	return outputLayout{
		packageName:    pkg,
		nativeDir:      dir,
		rpcDir:         filepath.Join(dir, "rpc"),
		rpcImportPath:  rpcImportPath,
		rpcPackageName: pkg + "rpc",
		gatewayPath:    filepath.Join(dir, "rpc", "contract.gateway.yaml"),
	}, nil
}

func renderProtoTransport(doc *orqcontract.Document, layout outputLayout) error {
	protoSource, err := renderProto(doc, layout.rpcImportPath, layout.rpcPackageName)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(layout.rpcDir, "contract.proto"), protoSource, 0o644); err != nil {
		return err
	}
	gatewayConfig, err := renderGatewayConfig(doc)
	if err != nil {
		return err
	}
	return os.WriteFile(layout.gatewayPath, gatewayConfig, 0o644)
}
