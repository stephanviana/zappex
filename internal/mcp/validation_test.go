package mcp

import (
	"encoding/json"
	"testing"
)

func TestAuthorizationIsValidatedBeforeCallingTool(t *testing.T) {
	schema := schemaObject([]string{"userAuthorized", "revision"}, map[string]any{"userAuthorized": map[string]any{"type": "boolean", "const": true}, "revision": map[string]any{"type": "integer"}})
	for _, raw := range []string{`null`, `[]`, `{}`, `{"userAuthorized":false,"revision":1}`, `{"userAuthorized":"true","revision":1}`, `{"userAuthorized":true,"revision":1.5}`, `{"userAuthorized":true,"revision":1,"unexpected":true}`} {
		if validateToolArguments(json.RawMessage(raw), schema) == nil {
			t.Fatalf("invalid authorization accepted: %s", raw)
		}
	}
	if err := validateToolArguments(json.RawMessage(`{"userAuthorized":true,"revision":1}`), schema); err != nil {
		t.Fatal(err)
	}
}
