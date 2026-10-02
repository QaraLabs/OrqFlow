package orqgen

import (
	"fmt"
	"go/token"
	"path"
	"strings"

	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

// GoImport declares a package qualifier usable by a graph binding type.
type GoImport struct {
	Path  string `json:"path"`
	Alias string `json:"alias"`
}

// ServiceBinding declares explicit input and output DTO types for one service topic.
type ServiceBinding struct {
	Input  string `json:"input"`
	Output string `json:"output"`
}

// GraphBindings supplies optional explicit Go types for native graph APIs.
// Omitted topics keep their map[string]any signatures.
type GraphBindings struct {
	Imports  []GoImport                `json:"imports,omitempty"`
	Start    string                    `json:"start,omitempty"`
	Services map[string]ServiceBinding `json:"services,omitempty"`
	Messages map[string]string         `json:"messages,omitempty"`
}

func validateGraphBindings(definition orqgraph.WorkflowDefinition, bindings GraphBindings) error {
	serviceTopics, receiveTopics := map[string]bool{}, map[string]bool{}
	for _, block := range definition.Blocks {
		if block.Topic == "" {
			continue
		}
		switch block.Kind {
		case orqgraph.BlockKindService:
			serviceTopics[block.Topic] = true
		case orqgraph.BlockKindReceive:
			receiveTopics[block.Topic] = true
		}
	}
	imports := make(map[string]string, len(bindings.Imports))
	paths := make(map[string]string, len(bindings.Imports))
	reserved := map[string]bool{"context": true, "fmt": true, "orqclient": true}
	generated := map[string]bool{"WorkflowID": true, "SemanticGraphHash": true, "WorkflowClient": true}
	if len(serviceTopics) > 0 {
		generated["WorkerHandlers"] = true
	}
	for topic := range serviceTopics {
		symbol := goIdentifier(topic)
		generated[symbol+"Handler"] = true
		generated[symbol+"HandlerFunc"] = true
		generated["Register"+symbol+"Handler"] = true
	}
	for topic := range receiveTopics {
		generated["Send"+goIdentifier(topic)] = true
		generated["Publish"+goIdentifier(topic)] = true
	}
	if bindings.Start != "" {
		generated["Start"+goIdentifier(definition.Name)] = true
	}
	for _, item := range bindings.Imports {
		if !validGoIdentifier(item.Alias) || reserved[item.Alias] {
			return fmt.Errorf("invalid or reserved Go import alias %q", item.Alias)
		}
		if item.Path == "" || strings.ContainsAny(item.Path, "\\ \t\n") || path.Clean(item.Path) != item.Path || strings.HasPrefix(item.Path, "/") || strings.HasPrefix(item.Path, "./") || strings.HasPrefix(item.Path, "../") {
			return fmt.Errorf("invalid Go import path %q", item.Path)
		}
		if previous, ok := imports[item.Alias]; ok {
			return fmt.Errorf("duplicate Go import alias %q for %q and %q", item.Alias, previous, item.Path)
		}
		if previous, ok := paths[item.Path]; ok {
			return fmt.Errorf("import path %q has Go aliases %q and %q", item.Path, previous, item.Alias)
		}
		if generated[item.Alias] {
			return fmt.Errorf("import alias %q collides with a generated identifier", item.Alias)
		}
		imports[item.Alias], paths[item.Path] = item.Path, item.Alias
	}
	used := map[string]bool{}
	check := func(label, value string) error {
		alias, member, ok := strings.Cut(value, ".")
		if !ok || strings.Contains(member, ".") || !validGoIdentifier(alias) || !validGoIdentifier(member) || !token.IsExported(member) {
			return fmt.Errorf("%s type %q must be an imported exported Go type selector", label, value)
		}
		if _, ok := imports[alias]; !ok {
			return fmt.Errorf("%s type %q uses undeclared import alias %q", label, value, alias)
		}
		used[alias] = true
		return nil
	}
	if bindings.Start != "" {
		if err := check("start", bindings.Start); err != nil {
			return err
		}
	}
	for topic, binding := range bindings.Services {
		if !serviceTopics[topic] {
			return fmt.Errorf("service binding references unknown topic %q", topic)
		}
		if binding.Input == "" || binding.Output == "" {
			return fmt.Errorf("service binding %q requires both input and output types", topic)
		}
		if err := check("service input", binding.Input); err != nil {
			return err
		}
		if err := check("service output", binding.Output); err != nil {
			return err
		}
	}
	for topic, goType := range bindings.Messages {
		if !receiveTopics[topic] {
			return fmt.Errorf("message binding references unknown topic %q", topic)
		}
		if err := check("message", goType); err != nil {
			return err
		}
	}
	for alias := range imports {
		if !used[alias] {
			return fmt.Errorf("unused Go import alias %q", alias)
		}
	}
	return nil
}

func validGoIdentifier(value string) bool {
	return value != "_" && token.IsIdentifier(value) && !token.Lookup(value).IsKeyword()
}
