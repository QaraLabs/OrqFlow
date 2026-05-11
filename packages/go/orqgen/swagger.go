package orqgen

import (
	"bytes"
	"fmt"
)

func renderSwaggerEmbed(b *bytes.Buffer) {
	fmt.Fprint(b, "//go:embed rpc/contract.swagger.json\n")
	fmt.Fprint(b, "var swaggerJSON []byte\n\n")
}

func renderSwaggerHandler(b *bytes.Buffer) {
	fmt.Fprint(b, "func ServeSwagger(w http.ResponseWriter, _ *http.Request) {\n\tw.Header().Set(\"Content-Type\", \"application/json\")\n\t_, _ = w.Write(swaggerJSON)\n}\n\n")
}
