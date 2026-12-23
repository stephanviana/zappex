package mcp

import (
	"encoding/json"
	"fmt"
	"reflect"
)

// Authorization is enforced by the server even when an MCP host skips schema validation.
func validateToolArguments(raw json.RawMessage, schema map[string]any) error {
	var args map[string]any
	if err := json.Unmarshal(raw, &args); err != nil || args == nil {
		return fmt.Errorf("Use um objeto JSON nos argumentos.")
	}
	properties, _ := schema["properties"].(map[string]any)
	required, _ := schema["required"].([]string)
	for _, name := range required {
		if _, ok := args[name]; !ok {
			return fmt.Errorf("Argumento obrigatório ausente: %s.", name)
		}
	}
	for name, value := range args {
		property, known := properties[name]
		if !known {
			return fmt.Errorf("Argumento desconhecido: %s.", name)
		}
		constraints, _ := property.(map[string]any)
		if expected, ok := constraints["const"]; ok && !reflect.DeepEqual(expected, value) {
			return fmt.Errorf("O argumento %s exige autorização explícita.", name)
		}
		switch constraints["type"] {
		case "boolean":
			if _, ok := value.(bool); !ok {
				return fmt.Errorf("Use booleano em %s.", name)
			}
		case "string":
			if _, ok := value.(string); !ok {
				return fmt.Errorf("Use texto em %s.", name)
			}
		case "integer":
			number, ok := value.(float64)
			if !ok || number != float64(int64(number)) {
				return fmt.Errorf("Use inteiro em %s.", name)
			}
		}
	}
	return nil
}
