package orqgen

import (
	"bytes"
	"fmt"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

func renderServer(b *bytes.Buffer, doc *orqcontract.Document) {
	f := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	f("type Server struct {\n")
	for _, receiver := range doc.Receivers {
		f("\t%s %s\n", orqcontract.UnexportName(receiver.Name), orqcontract.ExportName(receiver.Name))
	}
	for _, task := range doc.Tasks {
		f("\t%sTask %s\n", orqcontract.UnexportName(task.Name), taskCompletionHandlerName(task))
	}
	f("}\n\n")
	f("func NewServer() *Server { return &Server{} }\n\n")
	for _, receiver := range doc.Receivers {
		renderDeprecatedComment(b, receiver.Deprecated)
		f("func (s *Server) Register%s(handler %s) {\n", orqcontract.ExportName(receiver.Name), orqcontract.ExportName(receiver.Name))
		f("\ts.%s = handler\n}\n\n", orqcontract.UnexportName(receiver.Name))
		renderDeprecatedComment(b, receiver.Deprecated)
		f("func (s *Server) Register%sFunc(handler %sFunc) {\n", orqcontract.ExportName(receiver.Name), orqcontract.ExportName(receiver.Name))
		f("\ts.%s = handler\n}\n\n", orqcontract.UnexportName(receiver.Name))
	}
	for _, task := range doc.Tasks {
		handler := taskCompletionHandlerName(task)
		renderDeprecatedComment(b, task.Deprecated)
		f("func (s *Server) Register%s(handler %s) {\n", handler, handler)
		f("\ts.%sTask = handler\n}\n\n", orqcontract.UnexportName(task.Name))
		renderDeprecatedComment(b, task.Deprecated)
		f("func (s *Server) Register%sFunc(handler %sFunc) {\n", handler, handler)
		f("\ts.%sTask = handler\n}\n\n", orqcontract.UnexportName(task.Name))
	}
	f("func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {\n")
	f("\tif r.Method != http.MethodPost {\n\t\thttp.Error(w, \"method not allowed\", http.StatusMethodNotAllowed)\n\t\treturn\n\t}\n")
	f("\tswitch strings.Trim(r.URL.Path, \"/\") {\n")
	for _, receiver := range doc.Receivers {
		f("\tcase \"receivers/%s\":\n\t\ts.handle%s(w, r)\n", orqcontract.KebabName(receiver.Name), orqcontract.ExportName(receiver.Name))
	}
	for _, task := range doc.Tasks {
		f("\tcase \"tasks/%s/complete\":\n\t\ts.handle%s(w, r)\n", orqcontract.KebabName(task.Name), taskCompletionMethodName(task))
	}
	f("\tdefault:\n\t\thttp.NotFound(w, r)\n\t}\n}\n\n")
	for _, receiver := range doc.Receivers {
		name := orqcontract.ExportName(receiver.Name)
		method := receiverMethodName(receiver)
		f("func (s *Server) handle%s(w http.ResponseWriter, r *http.Request) {\n", name)
		f("\tif s.%s == nil {\n\t\thttp.Error(w, \"receiver is not registered\", http.StatusNotImplemented)\n\t\treturn\n\t}\n", orqcontract.UnexportName(receiver.Name))
		f("\tvar input %s\n\tif err := json.NewDecoder(r.Body).Decode(&input); err != nil {\n\t\thttp.Error(w, err.Error(), http.StatusBadRequest)\n\t\treturn\n\t}\n", orqcontract.ExportName(receiver.Accepts))
		if receiver.Returns == "" {
			f("\tif err := s.%s.Handle%s(r.Context(), input); err != nil {\n\t\thttp.Error(w, err.Error(), http.StatusInternalServerError)\n\t\treturn\n\t}\n", orqcontract.UnexportName(receiver.Name), method)
			f("\tw.WriteHeader(http.StatusNoContent)\n}\n\n")
			continue
		}
		f("\tout, err := s.%s.Handle%s(r.Context(), input)\n\tif err != nil {\n\t\thttp.Error(w, err.Error(), http.StatusInternalServerError)\n\t\treturn\n\t}\n", orqcontract.UnexportName(receiver.Name), method)
		f("\tw.Header().Set(\"Content-Type\", \"application/json\")\n\t_ = json.NewEncoder(w).Encode(out)\n}\n\n")
	}
	for _, task := range doc.Tasks {
		method := taskCompletionMethodName(task)
		name := taskCompletionTypeName(task)
		f("func (s *Server) handle%s(w http.ResponseWriter, r *http.Request) {\n", method)
		f("\tif s.%sTask == nil {\n\t\thttp.Error(w, \"task completer is not registered\", http.StatusNotImplemented)\n\t\treturn\n\t}\n", orqcontract.UnexportName(task.Name))
		f("\tvar input %s\n\tif err := json.NewDecoder(r.Body).Decode(&input); err != nil {\n\t\thttp.Error(w, err.Error(), http.StatusBadRequest)\n\t\treturn\n\t}\n", name)
		f("\tif err := s.%sTask.%s(r.Context(), input); err != nil {\n\t\thttp.Error(w, err.Error(), http.StatusInternalServerError)\n\t\treturn\n\t}\n", orqcontract.UnexportName(task.Name), method)
		f("\tw.WriteHeader(http.StatusNoContent)\n}\n\n")
	}
}

func renderGRPCBridge(b *bytes.Buffer, doc *orqcontract.Document) {
	renderSwaggerEmbed(b)
	renderGRPCServer(b, doc)
	renderGRPCReceiverServer(b, doc)
	renderGRPCTaskServer(b, doc)
	renderGatewayBridge(b, doc)
	renderSwaggerHandler(b)
	renderGatewayResponseStatus(b)
	renderTaskCompletionOutputConversions(b, doc)
}

func renderGRPCServer(b *bytes.Buffer, doc *orqcontract.Document) {
	f := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	serviceName := receiverServiceName(doc)
	f("type GRPCServerConfig struct {\n\tServerOptions []grpc.ServerOption\n\tReflection bool\n}\n\n")
	f("func DefaultGRPCServerConfig() GRPCServerConfig {\n\treturn GRPCServerConfig{Reflection: true}\n}\n\n")
	f("func (s *Server) NewGRPCServer(configs ...GRPCServerConfig) *grpc.Server {\n")
	f("\tconfig := DefaultGRPCServerConfig()\n\tif len(configs) > 0 {\n\t\tconfig = configs[0]\n\t}\n")
	f("\tserver := grpc.NewServer(config.ServerOptions...)\n\ts.RegisterGRPC(server)\n\tif config.Reflection {\n\t\treflection.Register(server)\n\t}\n\treturn server\n}\n\n")
	f("func (s *Server) RegisterGRPC(registrar grpc.ServiceRegistrar) {\n\trpc.Register%sServer(registrar, grpcReceiverServer{server: s})\n", serviceName)
	if len(doc.Tasks) > 0 {
		f("\trpc.Register%sServer(registrar, grpcTaskServer{server: s})\n", taskServiceName(doc))
	}
	f("}\n\n")
}

func renderGRPCReceiverServer(b *bytes.Buffer, doc *orqcontract.Document) {
	f := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	serviceName := receiverServiceName(doc)
	f("type grpcReceiverServer struct {\n\trpc.Unimplemented%sServer\n\tserver *Server\n}\n\n", serviceName)
	for _, receiver := range doc.Receivers {
		method := receiverMethodName(receiver)
		inputType := orqcontract.ExportName(receiver.Accepts)
		if receiver.Returns == "" {
			f("func (s grpcReceiverServer) %s(ctx context.Context, input *rpc.%s) (*emptypb.Empty, error) {\n", method, inputType)
			f("\tif s.server.%s == nil {\n\t\treturn nil, fmt.Errorf(\"receiver is not registered\")\n\t}\n", orqcontract.UnexportName(receiver.Name))
			f("\tif err := s.server.%s.Handle%s(ctx, fromRPC%s(input)); err != nil {\n\t\treturn nil, err\n\t}\n", orqcontract.UnexportName(receiver.Name), method, inputType)
			f("\tif err := grpc.SetHeader(ctx, metadata.Pairs(\"x-http-code\", \"204\")); err != nil {\n\t\treturn nil, err\n\t}\n\treturn &emptypb.Empty{}, nil\n}\n\n")
			continue
		}
		outputType := orqcontract.ExportName(receiver.Returns)
		f("func (s grpcReceiverServer) %s(ctx context.Context, input *rpc.%s) (*rpc.%s, error) {\n", method, inputType, outputType)
		f("\tif s.server.%s == nil {\n\t\treturn nil, fmt.Errorf(\"receiver is not registered\")\n\t}\n", orqcontract.UnexportName(receiver.Name))
		f("\tout, err := s.server.%s.Handle%s(ctx, fromRPC%s(input))\n\tif err != nil {\n\t\treturn nil, err\n\t}\n\treturn toRPC%s(out), nil\n}\n\n", orqcontract.UnexportName(receiver.Name), method, inputType, outputType)
	}
}

func renderGRPCTaskServer(b *bytes.Buffer, doc *orqcontract.Document) {
	if len(doc.Tasks) == 0 {
		return
	}
	f := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	serviceName := taskServiceName(doc)
	f("type grpcTaskServer struct {\n\trpc.Unimplemented%sServer\n\tserver *Server\n}\n\n", serviceName)
	for _, task := range doc.Tasks {
		method := taskCompletionMethodName(task)
		inputType := taskCompletionTypeName(task)
		f("func (s grpcTaskServer) %s(ctx context.Context, input *rpc.%s) (*emptypb.Empty, error) {\n", method, inputType)
		f("\tif s.server.%sTask == nil {\n\t\treturn nil, fmt.Errorf(\"task completer is not registered\")\n\t}\n", orqcontract.UnexportName(task.Name))
		f("\tcompletion := %s{RequestID: input.GetRequestId(), TaskID: input.GetTaskId(), Output: fromRPCTaskCompletionOutput(input.GetOutput())}\n", inputType)
		f("\tif err := s.server.%sTask.%s(ctx, completion); err != nil {\n\t\treturn nil, err\n\t}\n", orqcontract.UnexportName(task.Name), method)
		f("\tif err := grpc.SetHeader(ctx, metadata.Pairs(\"x-http-code\", \"204\")); err != nil {\n\t\treturn nil, err\n\t}\n\treturn &emptypb.Empty{}, nil\n}\n\n")
	}
}

func renderTaskCompletionOutputConversions(b *bytes.Buffer, doc *orqcontract.Document) {
	if len(doc.Tasks) == 0 {
		return
	}
	f := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	f("func fromRPCTaskCompletionOutput(value *structpb.Value) any {\n")
	f("\tif value == nil {\n\t\treturn nil\n\t}\n")
	f("\treturn value.AsInterface()\n}\n\n")
}
