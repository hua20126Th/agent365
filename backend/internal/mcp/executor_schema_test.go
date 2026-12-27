package mcp

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestValidateToolArgumentsAgainstSchema(t *testing.T) {
	tests := []struct {
		name      string
		arguments string
		schema    string
		wantErr   error
	}{
		{
			name:      "valid object",
			arguments: `{"query":"agent365","limit":5}`,
			schema: `{
				"type":"object",
				"properties":{
					"query":{"type":"string"},
					"limit":{"type":"integer"}
				},
				"required":["query"]
			}`,
		},
		{
			name:      "missing required field",
			arguments: `{"limit":5}`,
			schema: `{
				"type":"object",
				"properties":{
					"query":{"type":"string"},
					"limit":{"type":"integer"}
				},
				"required":["query"]
			}`,
			wantErr: ErrInvalidToolArguments,
		},
		{
			name:      "wrong field type",
			arguments: `{"query":123}`,
			schema: `{
				"type":"object",
				"properties":{
					"query":{"type":"string"}
				}
			}`,
			wantErr: ErrInvalidToolArguments,
		},
		{
			name:      "enum violation",
			arguments: `{"mode":"delete"}`,
			schema: `{
				"type":"object",
				"properties":{
					"mode":{"type":"string","enum":["read","write"]}
				}
			}`,
			wantErr: ErrInvalidToolArguments,
		},
		{
			name:      "number exceeds maximum",
			arguments: `{"limit":101}`,
			schema: `{
				"type":"object",
				"properties":{
					"limit":{"type":"integer","minimum":1,"maximum":100}
				}
			}`,
			wantErr: ErrInvalidToolArguments,
		},
		{
			name:      "nested object valid",
			arguments: `{"filter":{"enabled":true}}`,
			schema: `{
				"type":"object",
				"properties":{
					"filter":{
						"type":"object",
						"properties":{
							"enabled":{"type":"boolean"}
						},
						"required":["enabled"]
					}
				}
			}`,
		},
		{
			name:      "nested object invalid",
			arguments: `{"filter":{"enabled":"yes"}}`,
			schema: `{
				"type":"object",
				"properties":{
					"filter":{
						"type":"object",
						"properties":{
							"enabled":{"type":"boolean"}
						},
						"required":["enabled"]
					}
				}
			}`,
			wantErr: ErrInvalidToolArguments,
		},
		{
			name:      "invalid schema JSON",
			arguments: `{"query":"agent365"}`,
			schema:    `{"type":`,
			wantErr:   ErrInvalidToolSchema,
		},
		{
			name:      "schema root is not object",
			arguments: `{"query":"agent365"}`,
			schema:    `{"type":"string"}`,
			wantErr:   ErrInvalidToolSchema,
		},
		{
			name:      "empty schema",
			arguments: `{"query":"agent365"}`,
			schema:    ``,
			wantErr:   ErrInvalidToolSchema,
		},
		{
			name:      "invalid arguments",
			arguments: `{"query":`,
			schema:    `{"type":"object"}`,
			wantErr:   ErrInvalidToolArguments,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateToolArgumentsAgainstSchema(
				json.RawMessage(tt.arguments),
				json.RawMessage(tt.schema),
			)

			if tt.wantErr == nil {
				if err != nil {
					t.Fatalf("expected no error, got %v", err)
				}
				return
			}

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("expected error %v, got %v", tt.wantErr, err)
			}
		})
	}
}
