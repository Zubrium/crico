// Package coreconfig describes the Core configuration RPC contract.
package coreconfig

import "encoding/json"

type Field struct {
	Type        string           `json:"type"`
	Required    bool             `json:"required"`
	Sensitive   bool             `json:"sensitive,omitempty"`
	Block       bool             `json:"block,omitempty"`
	Fields      map[string]Field `json:"fields,omitempty"`
	Element     *Field           `json:"element,omitempty"`
	Description string           `json:"description,omitempty"`
}
type Descriptor struct {
	Type        string           `json:"type"`
	Description string           `json:"description,omitempty"`
	Fields      map[string]Field `json:"fields"`
	Outputs     map[string]Field `json:"outputs"`
	Operations  []string         `json:"operations"`
	Access      struct {
		ReadGroup  string `json:"read_group"`
		WriteGroup string `json:"write_group"`
	} `json:"access"`
	JSONSchema   json.RawMessage `json:"json_schema"`
	SchemaDigest string          `json:"schema_digest"`
}
type Description struct {
	SystemID  string                `json:"system_id"`
	Resources map[string]Descriptor `json:"resources"`
}
type Resource struct {
	Address      string         `json:"address"`
	OperationID  string         `json:"operation_id"`
	Intent       string         `json:"intent"`
	Desired      map[string]any `json:"desired"`
	Dependencies []string       `json:"dependencies"`
}
type Diagnostic struct {
	Level string `json:"level"`
	Path  string `json:"path,omitempty"`
	Code  string `json:"code"`
}
type Planned struct {
	Address          string       `json:"address"`
	OperationID      string       `json:"operation_id"`
	Action           string       `json:"action"`
	SchemaDigest     string       `json:"schema_digest"`
	ExpectedRevision string       `json:"expected_revision"`
	Permission       string       `json:"permission,omitempty"`
	Diagnostics      []Diagnostic `json:"diagnostics,omitempty"`
}
type Receipt struct {
	OperationID string `json:"operation_id"`
	Address     string `json:"address"`
	Status      string `json:"status"`
}
type ReadRequest struct {
	Source      string `json:"source"`
	Address     string `json:"address,omitempty"`
	OperationID string `json:"operation_id,omitempty"`
}
type PlannedFile struct {
	Version   string    `json:"version"`
	SystemID  string    `json:"system_id"`
	InputsMAC string    `json:"inputs_mac"`
	Resources []Planned `json:"resources"`
}

// Run records the last known state of each operation in a saved plan.
type Run struct {
	PlanDigest string            `json:"plan_digest"`
	States     map[string]string `json:"states"`
}
