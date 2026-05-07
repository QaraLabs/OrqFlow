package orqcontract

import "fmt"

func Validate(doc *Document) error {
	if doc.Syntax == "" {
		return fmt.Errorf("syntax is required")
	}
	if doc.Syntax != "orq/v1" {
		return fmt.Errorf("unsupported syntax %q", doc.Syntax)
	}
	if doc.Package == "" {
		return fmt.Errorf("package is required")
	}
	if doc.Options["sdk"] == "" {
		return fmt.Errorf("option sdk is required")
	}
	if doc.Options["sdk"] != "go" {
		return fmt.Errorf("unsupported sdk %q", doc.Options["sdk"])
	}
	types := map[string]string{}
	for _, alias := range doc.Aliases {
		if err := addType(types, alias.Name, "type alias"); err != nil {
			return err
		}
	}
	for _, st := range doc.Structs {
		if err := addType(types, st.Name, string(st.Kind)); err != nil {
			return err
		}
		seenTags := map[int]string{}
		seenFields := map[string]struct{}{}
		for _, field := range st.Fields {
			if field.Name == "" || field.Type.Name == "" {
				return fmt.Errorf("%s has incomplete field", st.Name)
			}
			if field.Tag <= 0 {
				return fmt.Errorf("%s.%s must use a positive tag", st.Name, field.Name)
			}
			if previous := seenTags[field.Tag]; previous != "" {
				return fmt.Errorf("%s fields %s and %s reuse tag %d", st.Name, previous, field.Name, field.Tag)
			}
			if _, ok := seenFields[field.Name]; ok {
				return fmt.Errorf("%s repeats field %s", st.Name, field.Name)
			}
			seenTags[field.Tag] = field.Name
			seenFields[field.Name] = struct{}{}
		}
		for _, relation := range st.Relations {
			if relation.Name == "" || relation.Target.Name == "" || relation.LocalField == "" || relation.RemoteType == "" || relation.RemoteField == "" {
				return fmt.Errorf("%s has incomplete relation", st.Name)
			}
			if _, ok := seenFields[relation.LocalField]; !ok {
				return fmt.Errorf("relation %s.%s uses unknown local field %s", st.Name, relation.Name, relation.LocalField)
			}
		}
	}
	for _, enum := range doc.Enums {
		if err := addType(types, enum.Name, "enum"); err != nil {
			return err
		}
		if len(enum.Values) == 0 {
			return fmt.Errorf("enum %s must contain values", enum.Name)
		}
		seenNames := map[string]struct{}{}
		seenValues := map[int]string{}
		for _, value := range enum.Values {
			if value.Name == "" {
				return fmt.Errorf("enum %s contains empty value name", enum.Name)
			}
			if _, ok := seenNames[value.Name]; ok {
				return fmt.Errorf("enum %s repeats value %s", enum.Name, value.Name)
			}
			if previous := seenValues[value.Value]; previous != "" {
				return fmt.Errorf("enum %s values %s and %s reuse number %d", enum.Name, previous, value.Name, value.Value)
			}
			seenNames[value.Name] = struct{}{}
			seenValues[value.Value] = value.Name
		}
	}
	for _, receiver := range doc.Receivers {
		if receiver.Accepts == "" {
			return fmt.Errorf("receiver %s must declare accepts", receiver.Name)
		}
	}
	for _, cube := range doc.Cubes {
		if cube.Input == "" || cube.Output == "" {
			return fmt.Errorf("cube %s must declare input and output", cube.Name)
		}
		if cube.Retry != nil && cube.Retry.MaxAttempts < 1 {
			return fmt.Errorf("cube %s retry max_attempts must be at least 1", cube.Name)
		}
	}
	flows := map[string]struct{}{}
	for _, flow := range doc.Flows {
		flows[flow.Name] = struct{}{}
	}
	seenLayouts := map[string]struct{}{}
	for _, layout := range doc.Layouts {
		if _, ok := flows[layout.Flow]; !ok {
			return fmt.Errorf("layout %s references unknown flow", layout.Flow)
		}
		if _, ok := seenLayouts[layout.Flow]; ok {
			return fmt.Errorf("layout %s is declared more than once", layout.Flow)
		}
		seenLayouts[layout.Flow] = struct{}{}
		seenBlocks := map[string]struct{}{}
		for _, block := range layout.Blocks {
			if block.BlockID == "" {
				return fmt.Errorf("layout %s contains empty block id", layout.Flow)
			}
			if _, ok := seenBlocks[block.BlockID]; ok {
				return fmt.Errorf("layout %s repeats block %s", layout.Flow, block.BlockID)
			}
			seenBlocks[block.BlockID] = struct{}{}
		}
	}
	return nil
}

func addType(types map[string]string, name, kind string) error {
	if name == "" {
		return fmt.Errorf("%s name is required", kind)
	}
	if previous := types[name]; previous != "" {
		return fmt.Errorf("%s %s conflicts with %s", kind, name, previous)
	}
	types[name] = kind
	return nil
}
