package config

import (
	"fmt"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

func blockExpressions(b *hclsyntax.Block) []hcl.Expression {
	var out []hcl.Expression
	for _, a := range b.Body.Attributes {
		out = append(out, a.Expr)
	}
	for _, child := range b.Body.Blocks {
		out = append(out, blockExpressions(child)...)
	}
	return out
}

func evalBlocks(blocks []*hclsyntax.Block, specs map[string]BlockSpec, ctx *hcl.EvalContext) (map[string]cty.Value, error) {
	return evalBlocksAt(blocks, specs, ctx, "")
}
func evalBlocksAt(blocks []*hclsyntax.Block, specs map[string]BlockSpec, ctx *hcl.EvalContext, path string) (map[string]cty.Value, error) {
	values := map[string][]cty.Value{}
	content := func(name string, b *hclsyntax.Block, spec BlockSpec, local *hcl.EvalContext) (cty.Value, error) {
		if len(b.Labels) > 0 {
			return cty.NilVal, fmt.Errorf("unexpected block labels")
		}
		fields := map[string]cty.Value{}
		for name, a := range b.Body.Attributes {
			v, d := a.Expr.Value(local)
			if d.HasErrors() {
				return cty.NilVal, fmt.Errorf("invalid block field %s", name)
			}
			fields[name] = v
		}
		nested, err := evalBlocksAt(b.Body.Blocks, spec.Blocks, local, path+name+".")
		if err != nil {
			return cty.NilVal, err
		}
		for name, v := range nested {
			if _, exists := fields[name]; exists {
				return cty.NilVal, fmt.Errorf("duplicate block %s", name)
			}
			fields[name] = v
		}
		return cty.ObjectVal(fields), nil
	}
	for _, b := range blocks {
		name := b.Type
		if name != "dynamic" {
			spec, ok := specs[name]
			if !ok {
				return nil, fmt.Errorf("unknown block %s", name)
			}
			v, err := content(name, b, spec, ctx)
			if err != nil {
				return nil, err
			}
			values[name] = append(values[name], v)
			continue
		}
		if len(b.Labels) != 1 {
			return nil, fmt.Errorf("dynamic requires a block type")
		}
		name = b.Labels[0]
		spec, ok := specs[name]
		if !ok {
			return nil, fmt.Errorf("unknown dynamic block %s", name)
		}
		each, ok := b.Body.Attributes["for_each"]
		if !ok || len(b.Body.Attributes) > 2 || len(b.Body.Blocks) != 1 || b.Body.Blocks[0].Type != "content" {
			return nil, fmt.Errorf("invalid dynamic block %s", name)
		}
		iterator := name
		for key, a := range b.Body.Attributes {
			if key == "for_each" {
				continue
			}
			if key != "iterator" {
				return nil, fmt.Errorf("invalid dynamic attribute %s", key)
			}
			iterator = hcl.ExprAsKeyword(a.Expr)
			if iterator == "" {
				return nil, fmt.Errorf("invalid iterator")
			}
		}
		collection, d := each.Expr.Value(ctx)
		if d.HasErrors() || collection.ContainsMarked() || !collection.IsWhollyKnown() || collection.IsNull() || !collection.CanIterateElements() {
			return nil, fmt.Errorf("unknown or invalid dynamic collection %s%s at %s", path, name, each.Expr.Range())
		}
		if collection.LengthInt() > 10000 {
			return nil, fmt.Errorf("too many dynamic blocks %s", name)
		}
		it := collection.ElementIterator()
		for it.Next() {
			key, value := it.Element()
			child := ctx.NewChild()
			child.Variables = map[string]cty.Value{iterator: cty.ObjectVal(map[string]cty.Value{"key": key, "value": value})}
			v, err := content(name, b.Body.Blocks[0], spec, child)
			if err != nil {
				return nil, err
			}
			values[name] = append(values[name], v)
		}
	}
	result := map[string]cty.Value{}
	for name, spec := range specs {
		items := values[name]
		if len(items) < spec.MinItems {
			return nil, fmt.Errorf("invalid block count %s%s: got %d, minimum %d", path, name, len(items), spec.MinItems)
		}
		maximum := spec.MaxItems
		if spec.Single {
			maximum = 1
		}
		if maximum > 0 && len(items) > maximum {
			return nil, fmt.Errorf("invalid block count %s%s: got %d, maximum %d", path, name, len(items), maximum)
		}
		if len(items) == 0 {
			continue
		}
		if spec.Single {
			result[name] = items[0]
		} else {
			result[name] = cty.TupleVal(items)
		}
	}
	return result, nil
}
