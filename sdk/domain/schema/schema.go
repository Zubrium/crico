// Package schema defines the public, serializable Crico type descriptions.
package schema

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

type Field struct {
	Description  string `json:"description,omitempty"`
	Type         string `json:"type"`
	Mandatory    bool   `json:"required"`
	IsSensitive  bool   `json:"sensitive,omitempty"`
	Replace      bool   `json:"requires_replace,omitempty"`
	AllowNull    bool   `json:"nullable,omitempty"`
	HasDefault   bool   `json:"has_default,omitempty"`
	DefaultValue any    `json:"default,omitempty"`
	Element      *Field `json:"element,omitempty"`
	Fields       Fields `json:"fields,omitempty"`
}

func String() Field { return Field{Type: "string"} }
func Bool() Field   { return Field{Type: "bool"} }
func Number() Field { return Field{Type: "number"} }

// File describes a verified streamed upload. Its wire value contains sha256 and size.
func File() Field                      { return Field{Type: "file"} }
func List(element Field) Field         { return Field{Type: "list", Element: &element} }
func Map(element Field) Field          { return Field{Type: "map", Element: &element} }
func Object(fields Fields) Field       { return Field{Type: "object", Fields: fields} }
func (f Field) Required() Field        { f.Mandatory = true; return f }
func (f Field) Sensitive() Field       { f.IsSensitive = true; return f }
func (f Field) RequiresReplace() Field { f.Replace = true; return f }
func (f Field) Nullable() Field        { f.AllowNull = true; return f }
func (f Field) Default(v any) Field    { f.HasDefault = true; f.DefaultValue = v; return f }

type Fields map[string]Field
type Resource struct {
	ValidatorPaths   [][]string       `json:"validator_paths,omitempty"`
	Type             string           `json:"type"`
	Description      string           `json:"description,omitempty"`
	Examples         []string         `json:"examples,omitempty"`
	Fields           Fields           `json:"fields"`
	Outputs          Fields           `json:"outputs,omitempty"`
	Preflight        bool             `json:"preflight,omitempty"`
	Operations       []string         `json:"operations,omitempty"`
	Rollback         []string         `json:"rollback,omitempty"`
	ReplacementOrder string           `json:"replacement_order,omitempty"`
	Blocks           map[string]Block `json:"blocks,omitempty"`
}

// Block describes a nested HCL block. A zero maximum means no upper bound.
type Block struct {
	Fields   Fields           `json:"fields"`
	Blocks   map[string]Block `json:"blocks,omitempty"`
	Single   bool             `json:"single,omitempty"`
	MinItems int              `json:"min_items,omitempty"`
	MaxItems int              `json:"max_items,omitempty"`
}

// ExpandBlocks adds the wire fields for nested blocks to a copy of the schema.
func (r Resource) ExpandBlocks() (Resource, error) {
	fields, err := blockFields(r.Fields, r.Blocks)
	if err != nil {
		return r, err
	}
	r.Fields = fields
	return r, nil
}
func blockFields(fields Fields, blocks map[string]Block) (Fields, error) {
	out := Fields{}
	for k, v := range fields {
		out[k] = v
	}
	for name, b := range blocks {
		if name == "" || b.Fields == nil || b.MinItems < 0 || b.MaxItems < 0 || b.MaxItems > 0 && b.MinItems > b.MaxItems || b.Single && (b.MinItems > 1 || b.MaxItems > 1) {
			return nil, fmt.Errorf("invalid block %s", name)
		}
		if _, ok := out[name]; ok {
			return nil, fmt.Errorf("duplicate block %s", name)
		}
		children, err := blockFields(b.Fields, b.Blocks)
		if err != nil {
			return nil, err
		}
		f := Object(children)
		if !b.Single {
			f = List(f)
		}
		if b.MinItems > 0 {
			f = f.Required()
		}
		out[name] = f
	}
	return out, nil
}

type Action struct {
	Type   string `json:"type"`
	Fields Fields `json:"fields"`
}
type DataSource struct {
	Type    string `json:"type"`
	Fields  Fields `json:"fields"`
	Outputs Fields `json:"outputs"`
}

// Event describes a versioned product event payload.
type Event struct {
	Type    string `json:"type"`
	Version string `json:"version"`
	Fields  Fields `json:"fields"`
}

// Migration describes a safe, declarative rename of top-level resource fields.
type Migration struct {
	ID      string                       `json:"id"`
	From    string                       `json:"from_version"`
	To      string                       `json:"to_version"`
	Renames map[string]map[string]string `json:"renames"`
}
type Parameter struct {
	Name  string `json:"name"`
	Field Field  `json:"field"`
}
type Function struct {
	Name       string      `json:"name"`
	Parameters []Parameter `json:"parameters"`
	Result     Field       `json:"result"`
}

func (a Action) Validate(v map[string]any) error {
	return (Resource{Type: a.Type, Fields: a.Fields}).Validate(v)
}
func (r Resource) Validate(v map[string]any) error {
	if err := validateFields(r.Fields, v, ""); err != nil {
		return err
	}
	return validateBlocks(r.Blocks, v, "")
}
func validateBlocks(blocks map[string]Block, v map[string]any, prefix string) error {
	for name, b := range blocks {
		var items []any
		if x, ok := v[name]; ok {
			if b.Single {
				items = []any{x}
			} else {
				items, _ = x.([]any)
			}
		}
		if len(items) < b.MinItems || b.MaxItems > 0 && len(items) > b.MaxItems || b.Single && len(items) > 1 {
			return fmt.Errorf("invalid block count at %s%s", prefix, name)
		}
		for _, item := range items {
			m, ok := item.(map[string]any)
			if !ok {
				return fmt.Errorf("invalid block at %s%s", prefix, name)
			}
			if err := validateBlocks(b.Blocks, m, prefix+name+"."); err != nil {
				return err
			}
		}
	}
	return nil
}
func (f Field) Validate(v any, path string) error {
	if v == nil {
		if f.AllowNull {
			return nil
		}
		return fmt.Errorf("null not allowed at %s", path)
	}
	valid := false
	switch f.Type {
	case "string":
		_, valid = v.(string)
	case "bool":
		_, valid = v.(bool)
	case "number":
		switch v.(type) {
		case float64, float32, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, json.Number:
			valid = true
		}
	case "file":
		m, ok := v.(map[string]any)
		if !ok || len(m) != 2 {
			break
		}
		hash, ok := m["sha256"].(string)
		if !ok || len(hash) != 64 || strings.ToLower(hash) != hash {
			break
		}
		if _, err := hex.DecodeString(hash); err != nil {
			break
		}
		var size float64
		switch n := m["size"].(type) {
		case float64:
			size = n
		case int:
			size = float64(n)
		case int64:
			size = float64(n)
		default:
			return fmt.Errorf("invalid file size at %s", path)
		}
		valid = size >= 0 && size <= 1<<53 && math.Trunc(size) == size
	case "list":
		a, ok := v.([]any)
		if !ok || f.Element == nil {
			break
		}
		for i, x := range a {
			if err := f.Element.Validate(x, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
		valid = true
	case "map":
		a, ok := v.(map[string]any)
		if !ok || f.Element == nil {
			break
		}
		for k, x := range a {
			if err := f.Element.Validate(x, path+"."+k); err != nil {
				return err
			}
		}
		valid = true
	case "object":
		a, ok := v.(map[string]any)
		if !ok {
			break
		}
		if err := validateFields(f.Fields, a, path+"."); err != nil {
			return err
		}
		valid = true
	}
	if !valid {
		return fmt.Errorf("expected %s at %s", f.Type, path)
	}
	return nil
}
func validateFields(fields Fields, v map[string]any, prefix string) error {
	for k := range v {
		if _, ok := fields[k]; !ok {
			return fmt.Errorf("unknown field %s%s", prefix, k)
		}
	}
	for k, f := range fields {
		x, ok := v[k]
		if !ok {
			if f.HasDefault {
				x = f.DefaultValue
			} else if !f.Mandatory {
				continue
			} else {
				return fmt.Errorf("required field %s%s", prefix, k)
			}
		}
		if err := f.Validate(x, prefix+k); err != nil {
			return err
		}
	}
	return nil
}

// Normalize applies defaults without replacing explicit nulls.
func (r Resource) Normalize(v map[string]any) (map[string]any, error) {
	if err := r.Validate(v); err != nil {
		return nil, err
	}
	out := map[string]any{}
	for k, f := range r.Fields {
		x, ok := v[k]
		if !ok {
			if !f.HasDefault {
				continue
			}
			x = f.DefaultValue
		}
		var err error
		x, err = normalizeField(f, x)
		if err != nil {
			return nil, err
		}
		out[k] = x
	}
	return out, nil
}
func normalizeField(f Field, v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	switch f.Type {
	case "object":
		return (Resource{Fields: f.Fields}).Normalize(v.(map[string]any))
	case "list":
		items := v.([]any)
		out := make([]any, len(items))
		for i, item := range items {
			n, err := normalizeField(*f.Element, item)
			if err != nil {
				return nil, err
			}
			out[i] = n
		}
		return out, nil
	case "map":
		items := v.(map[string]any)
		out := make(map[string]any, len(items))
		for k, item := range items {
			n, err := normalizeField(*f.Element, item)
			if err != nil {
				return nil, err
			}
			out[k] = n
		}
		return out, nil
	}
	return v, nil
}
func (f Field) Check() error {
	switch f.Type {
	case "string", "bool", "number", "file":
	case "list", "map":
		if f.Element == nil {
			return fmt.Errorf("missing element")
		}
		if err := f.Element.Check(); err != nil {
			return err
		}
	case "object":
		if f.Fields == nil {
			return fmt.Errorf("missing object fields")
		}
		for _, x := range f.Fields {
			if err := x.Check(); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unknown type %s", f.Type)
	}
	if f.HasDefault {
		return f.Validate(f.DefaultValue, "default")
	}
	return nil
}
func (f Field) ContainsSensitive() bool {
	if f.IsSensitive {
		return true
	}
	if f.Element != nil && f.Element.ContainsSensitive() {
		return true
	}
	for _, v := range f.Fields {
		if v.ContainsSensitive() {
			return true
		}
	}
	return false
}
func (f Field) ContainsFile() bool {
	if f.Type == "file" {
		return true
	}
	if f.Element != nil && f.Element.ContainsFile() {
		return true
	}
	for _, v := range f.Fields {
		if v.ContainsFile() {
			return true
		}
	}
	return false
}
