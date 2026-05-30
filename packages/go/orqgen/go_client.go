package orqgen

import (
	"bytes"
	"fmt"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

func renderClient(b *bytes.Buffer, doc *orqcontract.Document) {
	f := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	f("type ClientConfig struct {\n\tBaseURL string\n\tToken string\n\tHTTPClient *http.Client\n}\n\n")
	f("type Client struct {\n\tbaseURL string\n\ttoken string\n\thttpClient *http.Client\n}\n\n")
	f("func NewClient(config ClientConfig) *Client {\n")
	f("\thttpClient := config.HTTPClient\n\tif httpClient == nil {\n\t\thttpClient = http.DefaultClient\n\t}\n")
	f("\treturn &Client{baseURL: strings.TrimRight(config.BaseURL, \"/\"), token: config.Token, httpClient: httpClient}\n}\n\n")
	for _, receiver := range doc.Receivers {
		method := receiverMethodName(receiver)
		renderDeprecatedComment(b, receiver.Deprecated)
		if receiver.Returns == "" {
			f("func (c *Client) %s(ctx context.Context, input %s) error {\n", method, orqcontract.ExportName(receiver.Accepts))
			f("\treturn c.do(ctx, http.MethodPost, \"/receivers/%s\", input, nil)\n}\n\n", orqcontract.KebabName(receiver.Name))
			continue
		}
		f("func (c *Client) %s(ctx context.Context, input %s) (%s, error) {\n", method, orqcontract.ExportName(receiver.Accepts), orqcontract.ExportName(receiver.Returns))
		f("\tvar out %s\n", orqcontract.ExportName(receiver.Returns))
		f("\tif err := c.do(ctx, http.MethodPost, \"/receivers/%s\", input, &out); err != nil {\n\t\treturn out, err\n\t}\n\treturn out, nil\n}\n\n", orqcontract.KebabName(receiver.Name))
	}
	for _, task := range doc.Tasks {
		renderDeprecatedComment(b, task.Deprecated)
		f("func (c *Client) %s(ctx context.Context, input %s) error {\n", taskCompletionMethodName(task), taskCompletionTypeName(task))
		f("\treturn c.do(ctx, http.MethodPost, \"/tasks/%s/complete\", input, nil)\n}\n\n", orqcontract.KebabName(task.Name))
	}
	for _, st := range doc.Structs {
		if st.Kind != orqcontract.StructEntity {
			continue
		}
		entity := orqcontract.ExportName(st.Name)
		f("func (c *Client) Get%s(ctx context.Context, id string) (%s, error) {\n", entity, entity)
		f("\tvar out %s\n", entity)
		f("\tif err := c.do(ctx, http.MethodGet, \"/%s/\"+id, nil, &out); err != nil {\n\t\treturn out, err\n\t}\n\treturn out, nil\n}\n\n", orqcontract.KebabName(st.Name))
		for _, relation := range st.Relations {
			ret := orqcontract.ExportName(relation.Target.Name)
			if relation.Target.Repeated {
				ret = "[]" + ret
			}
			pathField := relationPathField(st, relation)
			f("func (c *Client) %s%s(ctx context.Context, value %s) (%s, error) {\n", entity, orqcontract.ExportName(relation.Name), entity, ret)
			f("\tvar out %s\n", ret)
			f("\tif err := c.do(ctx, http.MethodGet, \"/%s/\"+fmt.Sprint(value.%s)+\"/relations/%s\", nil, &out); err != nil {\n\t\treturn out, err\n\t}\n\treturn out, nil\n}\n\n", orqcontract.KebabName(st.Name), pathField, orqcontract.KebabName(relation.Name))
		}
	}
	f("func (c *Client) do(ctx context.Context, method string, path string, input any, output any) error {\n")
	f("\tvar body *bytes.Reader\n\tif input != nil {\n\t\traw, err := json.Marshal(input)\n\t\tif err != nil {\n\t\t\treturn err\n\t\t}\n\t\tbody = bytes.NewReader(raw)\n\t} else {\n\t\tbody = bytes.NewReader(nil)\n\t}\n")
	f("\trequest, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)\n\tif err != nil {\n\t\treturn err\n\t}\n")
	f("\trequest.Header.Set(\"Content-Type\", \"application/json\")\n\tif c.token != \"\" {\n\t\trequest.Header.Set(\"Authorization\", \"Bearer \"+c.token)\n\t}\n")
	f("\tresponse, err := c.httpClient.Do(request)\n\tif err != nil {\n\t\treturn err\n\t}\n\tdefer response.Body.Close()\n")
	f("\tif response.StatusCode < 200 || response.StatusCode >= 300 {\n\t\treturn fmt.Errorf(\"contract request failed: %%s\", response.Status)\n\t}\n")
	f("\tif output == nil {\n\t\treturn nil\n\t}\n\treturn json.NewDecoder(response.Body).Decode(output)\n}\n\n")
}

func relationPathField(st orqcontract.Struct, relation orqcontract.Relation) string {
	for _, field := range st.Fields {
		if field.Name == "id" {
			return orqcontract.ExportName(field.Name)
		}
	}
	return orqcontract.ExportName(relation.LocalField)
}
