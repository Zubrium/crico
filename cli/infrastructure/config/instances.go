package config

import (
	"fmt"
	"sort"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/zclconf/go-cty/cty"
)

func indexSuffix(key cty.Value) string {
	return "[" + string(hclwrite.TokensForValue(key).Bytes()) + "]"
}

// Instance keys are resolved before planning, so an unknown collection cannot
// accidentally be treated as an empty desired set.
func expandInstances(c *Config) error {
	original := append([]Resource(nil), c.Resources...)
	expanded := []Resource{}
	for _, r := range original {
		if r.Count == nil && r.ForEach == nil {
			expanded = append(expanded, r)
			continue
		}
		if r.Count != nil && r.ForEach != nil {
			return fmt.Errorf("count and for_each are mutually exclusive at %s", r.Address())
		}
		kind := "count"
		expr := r.Count
		if expr == nil {
			kind = "for_each"
			expr = r.ForEach
		}
		values, err := Evaluate(*c, Resource{Expressions: map[string]hcl.Expression{"value": expr}}, nil)
		if err != nil {
			return fmt.Errorf("cannot evaluate %s for %s at %s", kind, r.Address(), expr.Range())
		}
		v := values["value"]
		if v.ContainsMarked() || !v.IsWhollyKnown() || v.IsNull() {
			return fmt.Errorf("unknown %s for %s at %s", kind, r.Address(), expr.Range())
		}
		base := r.Address()
		if r.Count != nil {
			if v.Type() != cty.Number {
				return fmt.Errorf("count must be a number")
			}
			n, acc := v.AsBigFloat().Int64()
			if acc != 0 || n < 0 || n > 10000 {
				return fmt.Errorf("invalid count at %s", base)
			}
			r.InstanceKind = "count"
			c.Collections[base] = r
			for i := int64(0); i < n; i++ {
				x := r
				x.InstanceKey = cty.NumberIntVal(i)
				x.InstanceValue = x.InstanceKey
				x.Suffix = indexSuffix(x.InstanceKey)
				expanded = append(expanded, x)
			}
		} else {
			if !(v.Type().IsObjectType() || v.Type().IsMapType() || v.Type().IsSetType() && v.Type().ElementType() == cty.String) {
				return fmt.Errorf("for_each requires a map, object or string set at %s", base)
			}
			r.InstanceKind = "each"
			c.Collections[base] = r
			type pair struct{ k, v cty.Value }
			pairs := []pair{}
			it := v.ElementIterator()
			for it.Next() {
				k, val := it.Element()
				if v.Type().IsSetType() {
					k = val
				}
				pairs = append(pairs, pair{k, val})
			}
			if len(pairs) > 10000 {
				return fmt.Errorf("too many instances at %s", base)
			}
			sort.Slice(pairs, func(i, j int) bool { return pairs[i].k.AsString() < pairs[j].k.AsString() })
			for _, p := range pairs {
				x := r
				x.InstanceKey = p.k
				x.InstanceValue = p.v
				x.Suffix = indexSuffix(p.k)
				expanded = append(expanded, x)
			}
		}
	}
	c.Resources = expanded
	return nil
}
