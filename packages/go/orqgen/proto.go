package orqgen

import (
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

func runProtoc(rpcDir string, gatewayPath string) error {
	absGatewayPath, err := filepath.Abs(gatewayPath)
	if err != nil {
		return err
	}
	args := []string{
		"-I", ".",
		"--go_out", ".",
		"--go_opt", "paths=source_relative",
		"--go-grpc_out", ".",
		"--go-grpc_opt", "paths=source_relative",
		"--grpc-gateway_out", ".",
		"--grpc-gateway_opt", "paths=source_relative",
		"--grpc-gateway_opt", "grpc_api_configuration=" + absGatewayPath,
		"--openapiv2_out", ".",
		"--openapiv2_opt", "allow_merge=true,merge_file_name=contract",
		"--openapiv2_opt", "grpc_api_configuration=" + absGatewayPath,
		"contract.proto",
	}
	cmd := exec.Command("protoc", args...)
	cmd.Dir = rpcDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("generate protobuf transport: %w\n%s", err, out)
	}
	return nil
}

func renderProto(doc *orqcontract.Document, rpcImportPath string, rpcPackageName string) ([]byte, error) {
	var b bytes.Buffer
	f := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	f("syntax = \"proto3\";\n\n")
	f("package %s;\n\n", doc.Package)
	f("option go_package = \"%s;%s\";\n\n", rpcImportPath, rpcPackageName)
	if hasEmptyTransportResponse(doc) {
		f("import \"google/protobuf/empty.proto\";\n\n")
	}
	if len(doc.Tasks) > 0 {
		f("import \"google/protobuf/struct.proto\";\n\n")
	}
	for _, enum := range doc.Enums {
		renderProtoEnum(&b, enum)
	}
	for _, st := range doc.Structs {
		renderProtoMessage(&b, doc, st)
	}
	for _, task := range doc.Tasks {
		renderProtoTaskCompletion(&b, task)
	}
	serviceName := receiverServiceName(doc)
	f("service %s {\n", serviceName)
	for _, receiver := range doc.Receivers {
		if receiver.Deprecated != "" {
			f("  // Deprecated: %s\n", receiver.Deprecated)
		}
		output := "." + doc.Package + "." + orqcontract.ExportName(receiver.Returns)
		if receiver.Returns == "" {
			output = "google.protobuf.Empty"
		}
		f("  rpc %s(.%s.%s) returns (%s)", receiverMethodName(receiver), doc.Package, orqcontract.ExportName(receiver.Accepts), output)
		if receiver.Deprecated != "" {
			f(" {\n    option deprecated = true;\n  }\n")
		} else {
			f(";\n")
		}
	}
	f("}\n")
	if len(doc.Tasks) > 0 {
		taskService := taskServiceName(doc)
		f("\nservice %s {\n", taskService)
		for _, task := range doc.Tasks {
			if task.Deprecated != "" {
				f("  // Deprecated: %s\n", task.Deprecated)
			}
			f("  rpc %s(.%s.%s) returns (google.protobuf.Empty)", taskCompletionMethodName(task), doc.Package, taskCompletionTypeName(task))
			if task.Deprecated != "" {
				f(" {\n    option deprecated = true;\n  }\n")
			} else {
				f(";\n")
			}
		}
		f("}\n")
	}
	return b.Bytes(), nil
}

func renderProtoEnum(b *bytes.Buffer, enum orqcontract.Enum) {
	enumName := orqcontract.ExportName(enum.Name)
	if enum.Deprecated != "" {
		fmt.Fprintf(b, "// Deprecated: %s\n", enum.Deprecated)
	}
	fmt.Fprintf(b, "enum %s {\n", enumName)
	if enum.Deprecated != "" {
		fmt.Fprint(b, "  option deprecated = true;\n")
	}
	if len(enum.Values) == 0 || enum.Values[0].Value != 0 {
		fmt.Fprintf(b, "  %s_UNSPECIFIED = 0;\n", protoEnumPrefix(enum.Name))
	}
	for _, value := range enum.Values {
		if value.Deprecated != "" {
			fmt.Fprintf(b, "  // Deprecated: %s\n", value.Deprecated)
		}
		fmt.Fprintf(b, "  %s_%s = %d", protoEnumPrefix(enum.Name), protoEnumValueName(value.Name), value.Value)
		if value.Deprecated != "" {
			fmt.Fprint(b, " [deprecated = true]")
		}
		fmt.Fprint(b, ";\n")
	}
	fmt.Fprint(b, "}\n\n")
}

func renderProtoMessage(b *bytes.Buffer, doc *orqcontract.Document, st orqcontract.Struct) {
	name := orqcontract.ExportName(st.Name)
	if st.Deprecated != "" {
		fmt.Fprintf(b, "// Deprecated: %s\n", st.Deprecated)
	}
	fmt.Fprintf(b, "message %s {\n", name)
	if st.Deprecated != "" {
		fmt.Fprint(b, "  option deprecated = true;\n")
	}
	for _, field := range st.Fields {
		if field.Deprecated != "" {
			fmt.Fprintf(b, "  // Deprecated: %s\n", field.Deprecated)
		}
		repeated := ""
		item := field.Type
		if field.Type.Repeated {
			repeated = "repeated "
			item.Repeated = false
		}
		options := []string{fmt.Sprintf("json_name = %q", field.Name)}
		if field.Deprecated != "" {
			options = append(options, "deprecated = true")
		}
		fmt.Fprintf(b, "  %s%s %s = %d [%s];\n", repeated, protoType(doc, item), protoFieldName(field.Name), field.Tag, strings.Join(options, ", "))
	}
	fmt.Fprint(b, "}\n\n")
}

func renderProtoTaskCompletion(b *bytes.Buffer, task orqcontract.Task) {
	name := taskCompletionTypeName(task)
	if task.Deprecated != "" {
		fmt.Fprintf(b, "// Deprecated: %s\n", task.Deprecated)
	}
	fmt.Fprintf(b, "message %s {\n", name)
	if task.Deprecated != "" {
		fmt.Fprint(b, "  option deprecated = true;\n")
	}
	fmt.Fprint(b, "  string request_id = 1 [json_name = \"requestId\"];\n")
	fmt.Fprint(b, "  string task_id = 2 [json_name = \"taskId\"];\n")
	fmt.Fprint(b, "  google.protobuf.Value output = 3 [json_name = \"output\"];\n")
	fmt.Fprint(b, "}\n\n")
}

func protoType(doc *orqcontract.Document, ref orqcontract.TypeRef) string {
	if scalar := resolvedScalarName(doc, ref.Name); scalar != "" {
		return protoScalarType(scalar)
	}
	return orqcontract.ExportName(ref.Name)
}
