// Package domain contains CLI models and rules independent of adapters.
package wire

type Field struct {
	Description     string           `json:"description,omitempty"`
	Type            string           `json:"type"`
	Required        bool             `json:"required"`
	Sensitive       bool             `json:"sensitive,omitempty"`
	RequiresReplace bool             `json:"requires_replace,omitempty"`
	Nullable        bool             `json:"nullable,omitempty"`
	HasDefault      bool             `json:"has_default,omitempty"`
	Default         any              `json:"default,omitempty"`
	Element         *Field           `json:"element,omitempty"`
	Fields          map[string]Field `json:"fields,omitempty"`
}
type Resource struct {
	Type             string           `json:"type"`
	Description      string           `json:"description,omitempty"`
	Examples         []string         `json:"examples,omitempty"`
	Fields           map[string]Field `json:"fields"`
	Outputs          map[string]Field `json:"outputs,omitempty"`
	Preflight        bool             `json:"preflight,omitempty"`
	Operations       []string         `json:"operations,omitempty"`
	Rollback         []string         `json:"rollback,omitempty"`
	ReplacementOrder string           `json:"replacement_order,omitempty"`
	Blocks           map[string]Block `json:"blocks,omitempty"`
}
type Block struct {
	Fields   map[string]Field `json:"fields"`
	Blocks   map[string]Block `json:"blocks,omitempty"`
	Single   bool             `json:"single,omitempty"`
	MinItems int              `json:"min_items,omitempty"`
	MaxItems int              `json:"max_items,omitempty"`
}
type Schema struct {
	EventTypes      []EventType         `json:"event_types,omitempty"`
	BatchGroupSize  int                 `json:"batch_group_size,omitempty"`
	BatchTypes      []string            `json:"batch_types,omitempty"`
	AtomicGroupSize int                 `json:"atomic_group_size,omitempty"`
	AtomicTypes     []string            `json:"atomic_types,omitempty"`
	API             string              `json:"api_version"`
	ID              string              `json:"service_id"`
	Version         string              `json:"schema_version"`
	Resources       map[string]Resource `json:"resources"`
	Actions         map[string]Resource `json:"actions,omitempty"`
	Functions       map[string]Function `json:"functions,omitempty"`
	DataSources     map[string]Resource `json:"data_sources,omitempty"`
	Capabilities    map[string]bool     `json:"capabilities,omitempty"`
	MaxParallelism  int                 `json:"max_parallelism"`
}
type EventType struct {
	Type    string           `json:"type"`
	Version string           `json:"version"`
	Fields  map[string]Field `json:"fields"`
}
