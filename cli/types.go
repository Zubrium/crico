package cli

import (
	"encoding/json"
	"fmt"

	"github.com/Zubrium/crico/cli/internal/config"

	"github.com/zclconf/go-cty/cty"
	ctyjson "github.com/zclconf/go-cty/cty/json"
)

func blockSpecs(blocks map[string]Block) map[string]config.BlockSpec {
	out := map[string]config.BlockSpec{}
	for name, b := range blocks {
		out[name] = config.BlockSpec{Single: b.Single, MinItems: b.MinItems, MaxItems: b.MaxItems, Blocks: blockSpecs(b.Blocks)}
	}
	return out
}

func sensitive(f Field) bool {
	if f.Sensitive {
		return true
	}
	if f.Element != nil && sensitive(*f.Element) {
		return true
	}
	for _, v := range f.Fields {
		if sensitive(v) {
			return true
		}
	}
	return false
}
func compatible(f Field, t cty.Type) bool {
	if t == cty.DynamicPseudoType {
		return true
	}
	switch f.Type {
	case "string":
		return t.Equals(cty.String)
	case "bool":
		return t.Equals(cty.Bool)
	case "number":
		return t.Equals(cty.Number)
	case "file":
		return t.IsObjectType() || t.IsMapType()
	case "list":
		return t.IsTupleType() || t.IsListType() || t.IsSetType()
	case "map", "object":
		return t.IsObjectType() || t.IsMapType()
	}
	return false
}
func normalizeValue(f Field, v any) (any, error) {
	if v == nil {
		if f.Nullable {
			return nil, nil
		}
		return nil, fmt.Errorf("null not allowed")
	}
	switch f.Type {
	case "string":
		if _, ok := v.(string); ok {
			return v, nil
		}
	case "bool":
		if _, ok := v.(bool); ok {
			return v, nil
		}
	case "number":
		if _, ok := v.(float64); ok {
			return v, nil
		}
	case "list":
		list, ok := v.([]any)
		if !ok || f.Element == nil {
			break
		}
		out := make([]any, len(list))
		for i, x := range list {
			n, err := normalizeValue(*f.Element, x)
			if err != nil {
				return nil, err
			}
			out[i] = n
		}
		return out, nil
	case "map":
		m, ok := v.(map[string]any)
		if !ok || f.Element == nil {
			break
		}
		out := map[string]any{}
		for k, x := range m {
			n, err := normalizeValue(*f.Element, x)
			if err != nil {
				return nil, err
			}
			out[k] = n
		}
		return out, nil
	case "object":
		m, ok := v.(map[string]any)
		if !ok {
			break
		}
		return normalizeFields(f.Fields, m)
	}
	return nil, fmt.Errorf("expected %s", f.Type)
}
func normalizeFields(def map[string]Field, values map[string]any) (map[string]any, error) {
	for k := range values {
		if _, ok := def[k]; !ok {
			return nil, fmt.Errorf("unknown field %s", k)
		}
	}
	out := map[string]any{}
	for k, f := range def {
		v, ok := values[k]
		if !ok {
			if f.HasDefault {
				v = f.Default
			} else if f.Required {
				return nil, fmt.Errorf("required %s", k)
			} else {
				continue
			}
		}
		x, err := normalizeValue(f, v)
		if err != nil {
			return nil, err
		}
		out[k] = x
	}
	return out, nil
}
func decodeField(f Field, v cty.Value) (any, bool, error) {
	if v.ContainsMarked() || !compatible(f, v.Type()) {
		return nil, false, fmt.Errorf("type mismatch")
	}
	if !v.IsWhollyKnown() {
		return nil, false, nil
	}
	if v.IsNull() {
		if f.Nullable {
			return nil, true, nil
		}
		return nil, false, fmt.Errorf("null not allowed")
	}
	data, err := ctyjson.Marshal(v, v.Type())
	if err != nil {
		return nil, false, err
	}
	var raw any
	if err = json.Unmarshal(data, &raw); err != nil {
		return nil, false, err
	}
	raw, err = normalizeValue(f, raw)
	return raw, true, err
}
func fieldType(f Field) (cty.Type, error) {
	switch f.Type {
	case "string":
		return cty.String, nil
	case "bool":
		return cty.Bool, nil
	case "number":
		return cty.Number, nil
	case "file":
		return cty.Object(map[string]cty.Type{"sha256": cty.String, "size": cty.Number}), nil
	case "list", "map":
		if f.Element == nil {
			break
		}
		e, err := fieldType(*f.Element)
		if err != nil {
			return cty.NilType, err
		}
		if f.Type == "list" {
			return cty.List(e), nil
		}
		return cty.Map(e), nil
	case "object":
		fields := map[string]cty.Type{}
		for k, v := range f.Fields {
			t, err := fieldType(v)
			if err != nil {
				return cty.NilType, err
			}
			fields[k] = t
		}
		return cty.Object(fields), nil
	}
	return cty.NilType, fmt.Errorf("unsupported type %s", f.Type)
}
func jsonValue(raw any) (cty.Value, error) {
	data, err := json.Marshal(raw)
	if err != nil {
		return cty.NilVal, err
	}
	t, err := ctyjson.ImpliedType(data)
	if err != nil {
		return cty.NilVal, err
	}
	return ctyjson.Unmarshal(data, t)
}
