package orqgraph

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// Parse decodes a versioned graph document. Unknown fields, duplicate object
// keys, and trailing JSON values are rejected so graph behavior is never lost
// silently during a read/write cycle.
func Parse(data []byte) (WorkflowDefinition, error) {
	definition, err := Decode(data)
	if err != nil {
		return WorkflowDefinition{}, err
	}
	if err := Validate(definition); err != nil {
		return WorkflowDefinition{}, err
	}
	return definition, nil
}

// Decode reads a graph draft without requiring it to be executable yet. It
// retains Parse's strict JSON checks; call Validate before deployment.
func Decode(data []byte) (WorkflowDefinition, error) {
	if err := rejectDuplicateKeys(data); err != nil {
		return WorkflowDefinition{}, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var definition WorkflowDefinition
	if err := dec.Decode(&definition); err != nil {
		return WorkflowDefinition{}, fmt.Errorf("decode workflow graph: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return WorkflowDefinition{}, fmt.Errorf("decode workflow graph: trailing JSON value")
		}
		return WorkflowDefinition{}, fmt.Errorf("decode workflow graph: %w", err)
	}
	return definition, nil
}

func rejectDuplicateKeys(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := scanJSONValue(dec, "$"); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		if err == nil {
			return fmt.Errorf("decode workflow graph: trailing JSON value")
		}
		return fmt.Errorf("decode workflow graph: %w", err)
	}
	return nil
}

func scanJSONValue(dec *json.Decoder, path string) error {
	tok, err := dec.Token()
	if err != nil {
		return fmt.Errorf("decode workflow graph at %s: %w", path, err)
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for dec.More() {
			keyToken, err := dec.Token()
			if err != nil {
				return fmt.Errorf("decode workflow graph at %s: %w", path, err)
			}
			key, ok := keyToken.(string)
			if !ok {
				return fmt.Errorf("decode workflow graph at %s: object key is not a string", path)
			}
			if seen[key] {
				return fmt.Errorf("decode workflow graph: duplicate key %q at %s", key, path)
			}
			seen[key] = true
			if err := scanJSONValue(dec, path+"."+key); err != nil {
				return err
			}
		}
		_, err = dec.Token()
		if err != nil {
			return fmt.Errorf("decode workflow graph at %s: %w", path, err)
		}
	case '[':
		for index := 0; dec.More(); index++ {
			if err := scanJSONValue(dec, fmt.Sprintf("%s[%d]", path, index)); err != nil {
				return err
			}
		}
		_, err = dec.Token()
		if err != nil {
			return fmt.Errorf("decode workflow graph at %s: %w", path, err)
		}
	default:
		return fmt.Errorf("decode workflow graph at %s: unexpected delimiter %q", path, delim)
	}
	return nil
}
