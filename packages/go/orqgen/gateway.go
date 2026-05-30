package orqgen

import (
	"bytes"
	"fmt"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

func renderGatewayBridge(b *bytes.Buffer, doc *orqcontract.Document) {
	f := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	serviceName := receiverServiceName(doc)
	f("func NewGateway(ctx context.Context, endpoint string, options ...gatewayruntime.ServeMuxOption) (http.Handler, error) {\n")
	f("\tmuxOptions := append([]gatewayruntime.ServeMuxOption{gatewayruntime.WithForwardResponseOption(forwardResponseStatus)}, options...)\n")
	f("\tmux := gatewayruntime.NewServeMux(muxOptions...)\n")
	f("\tif err := rpc.Register%sHandlerFromEndpoint(ctx, mux, endpoint, []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}); err != nil {\n\t\treturn nil, err\n\t}\n", serviceName)
	if len(doc.Tasks) > 0 {
		f("\tif err := rpc.Register%sHandlerFromEndpoint(ctx, mux, endpoint, []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}); err != nil {\n\t\treturn nil, err\n\t}\n", taskServiceName(doc))
	}
	f("\troot := http.NewServeMux()\n\troot.HandleFunc(\"/swagger.json\", ServeSwagger)\n\troot.Handle(\"/\", mux)\n\treturn root, nil\n}\n\n")
}

func renderGatewayResponseStatus(b *bytes.Buffer) {
	f := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	f("func forwardResponseStatus(ctx context.Context, w http.ResponseWriter, _ proto.Message) error {\n")
	f("\tmetadata, ok := gatewayruntime.ServerMetadataFromContext(ctx)\n\tif !ok {\n\t\treturn nil\n\t}\n")
	f("\tvalues := metadata.HeaderMD.Get(\"x-http-code\")\n\tif len(values) == 0 {\n\t\treturn nil\n\t}\n")
	f("\tcode, err := strconv.Atoi(values[0])\n\tif err != nil {\n\t\treturn err\n\t}\n\tdelete(metadata.HeaderMD, \"x-http-code\")\n\tdelete(w.Header(), \"Grpc-Metadata-X-Http-Code\")\n\tw.WriteHeader(code)\n\treturn nil\n}\n\n")
}

func renderGatewayConfig(doc *orqcontract.Document) ([]byte, error) {
	var b bytes.Buffer
	f := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	serviceName := receiverServiceName(doc)
	f("type: google.api.Service\n")
	f("config_version: 3\n\n")
	f("http:\n")
	f("  rules:\n")
	for _, receiver := range doc.Receivers {
		f("    - selector: %s.%s.%s\n", doc.Package, serviceName, receiverMethodName(receiver))
		f("      post: /receivers/%s\n", orqcontract.KebabName(receiver.Name))
		f("      body: \"*\"\n")
	}
	if len(doc.Tasks) > 0 {
		taskService := taskServiceName(doc)
		for _, task := range doc.Tasks {
			f("    - selector: %s.%s.%s\n", doc.Package, taskService, taskCompletionMethodName(task))
			f("      post: /tasks/%s/complete\n", orqcontract.KebabName(task.Name))
			f("      body: \"*\"\n")
		}
	}
	return b.Bytes(), nil
}
