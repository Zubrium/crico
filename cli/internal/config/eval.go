package config

import (
	"fmt"
	"sort"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/function"
	"github.com/zclconf/go-cty/cty/function/stdlib"
)

func expandDependencies(c *Config, declared map[string]bool) error {
	var refs func([]hcl.Traversal, map[string]bool) ([]string, error)
	refs = func(trs []hcl.Traversal, visiting map[string]bool) ([]string, error) {
		var out []string
		for _, tr := range trs {
			switch tr.RootName() {
			case "resource", "data":
				if len(tr) < 3 {
					return nil, fmt.Errorf("incomplete resource reference")
				}
				a, ok := tr[1].(hcl.TraverseAttr)
				b, ok2 := tr[2].(hcl.TraverseAttr)
				if !ok || !ok2 {
					return nil, fmt.Errorf("invalid resource reference")
				}
				addr := a.Name + "." + b.Name
				if tr.RootName() == "data" {
					addr = "data." + addr
				}
				if len(tr) > 3 {
					if i, ok := tr[3].(hcl.TraverseIndex); ok && i.Key.IsKnown() && !i.Key.IsNull() && (i.Key.Type() == cty.String || i.Key.Type() == cty.Number) {
						addr += indexSuffix(i.Key)
					}
				}
				out = append(out, addr)
			case "local":
				if len(tr) < 2 {
					return nil, fmt.Errorf("incomplete local reference")
				}
				a, ok := tr[1].(hcl.TraverseAttr)
				if !ok {
					return nil, fmt.Errorf("invalid local reference")
				}
				e, ok := c.Locals[a.Name]
				if !ok {
					return nil, fmt.Errorf("unknown local %s", a.Name)
				}
				if visiting[a.Name] {
					return nil, fmt.Errorf("local cycle at %s", a.Name)
				}
				visiting[a.Name] = true
				sub, err := refs(e.Variables(), visiting)
				delete(visiting, a.Name)
				if err != nil {
					return nil, err
				}
				out = append(out, sub...)
			}
		}
		return out, nil
	}
	// Check even unused locals for cycles and invalid local references.
	for name, e := range c.Locals {
		if _, err := refs(e.Variables(), map[string]bool{name: true}); err != nil {
			return err
		}
	}
	for i := range c.Resources {
		r := &c.Resources[i]
		ranges := map[string]hcl.Range{}
		for dep, span := range r.DependencyRanges {
			ranges[dep] = span
		}
		r.DependencyRanges = ranges
		for _, e := range r.Expressions {
			deps, err := refs(e.Variables(), map[string]bool{})
			if err != nil {
				return err
			}
			r.Dependencies = append(r.Dependencies, deps...)
			for _, dep := range deps {
				r.DependencyRanges[dep] = e.Range()
			}
		}
		for _, block := range r.Blocks {
			for _, e := range blockExpressions(block) {
				deps, err := refs(e.Variables(), map[string]bool{})
				if err != nil {
					return err
				}
				r.Dependencies = append(r.Dependencies, deps...)
				for _, dep := range deps {
					r.DependencyRanges[dep] = e.Range()
				}
			}
		}
		seen := map[string]bool{}
		unique := []string{}
		for _, dep := range r.Dependencies {
			candidates := []string{dep}
			if !declared[dep] {
				if _, ok := c.Collections[dep]; !ok {
					return fmt.Errorf("invalid dependency %s", dep)
				}
				candidates = nil
				for _, instance := range c.Resources {
					if instance.Type+"."+instance.Name == dep && !instance.Action && !instance.Data || instance.Data && "data."+instance.Type+"."+instance.Name == dep {
						candidates = append(candidates, instance.Address())
					}
				}
			}
			for _, candidate := range candidates {
				if candidate == r.Address() {
					return fmt.Errorf("self dependency %s", candidate)
				}
				if !seen[candidate] {
					unique = append(unique, candidate)
					seen[candidate] = true
				}
				if span, ok := r.DependencyRanges[dep]; ok {
					r.DependencyRanges[candidate] = span
				}
			}
		}
		sort.Strings(unique)
		r.Dependencies = unique
	}
	return nil
}

// OrderedResources returns providers before consumers and rejects cycles.
func OrderedResources(resources []Resource) ([]Resource, error) {
	pending := map[string]Resource{}
	for _, r := range resources {
		pending[r.Address()] = r
	}
	done := map[string]bool{}
	out := []Resource{}
	for len(pending) > 0 {
		ready := []string{}
		for addr, r := range pending {
			ok := true
			for _, dep := range r.Dependencies {
				if !done[dep] {
					ok = false
				}
			}
			if ok {
				ready = append(ready, addr)
			}
		}
		if len(ready) == 0 {
			return nil, fmt.Errorf("resource dependency cycle: %s", dependencyCycle(pending))
		}
		sort.Strings(ready)
		for _, a := range ready {
			out = append(out, pending[a])
			delete(pending, a)
			done[a] = true
		}
	}
	return out, nil
}

func dependencyCycle(pending map[string]Resource) string {
	visited := map[string]int{}
	stack := []string{}
	var visit func(string) string
	visit = func(addr string) string {
		if visited[addr] == 1 {
			start := 0
			for stack[start] != addr {
				start++
			}
			chain := append(append([]string(nil), stack[start:]...), addr)
			parts := make([]string, 0, len(chain))
			for i, a := range chain[:len(chain)-1] {
				r := pending[a]
				span, ok := r.DependencyRanges[chain[i+1]]
				if !ok {
					span = r.Source
				}
				parts = append(parts, fmt.Sprintf("%s (%s)", a, span.String()))
			}
			return strings.Join(append(parts, addr), " -> ")
		}
		if visited[addr] == 2 {
			return ""
		}
		r, ok := pending[addr]
		if !ok {
			return ""
		}
		visited[addr] = 1
		stack = append(stack, addr)
		deps := append([]string(nil), r.Dependencies...)
		sort.Strings(deps)
		for _, dep := range deps {
			if cycle := visit(dep); cycle != "" {
				return cycle
			}
		}
		stack = stack[:len(stack)-1]
		visited[addr] = 2
		return ""
	}
	names := make([]string, 0, len(pending))
	for addr := range pending {
		names = append(names, addr)
	}
	sort.Strings(names)
	for _, addr := range names {
		if cycle := visit(addr); cycle != "" {
			return cycle
		}
	}
	return "unresolved dependencies"
}
func (c Config) EvalResource(r Resource, outputs map[string]map[string]cty.Value, specs ...map[string]BlockSpec) (map[string]cty.Value, error) {
	groups := map[string]map[string]cty.Value{}
	dataGroups := map[string]map[string]cty.Value{}
	instances := map[string][]Resource{}
	for _, res := range c.Resources {
		if res.Action {
			continue
		}
		base := res.Type + "." + res.Name
		if res.Data {
			base = "data." + base
		}
		instances[base] = append(instances[base], res)
	}
	for base, res := range c.Collections {
		if !res.Action {
			if _, ok := instances[base]; !ok {
				instances[base] = nil
			}
		}
	}
	object := func(res Resource) cty.Value {
		o := outputs[res.Address()]
		if o == nil {
			o = map[string]cty.Value{}
		}
		if res.Data {
			return cty.ObjectVal(o)
		}
		return cty.ObjectVal(map[string]cty.Value{"outputs": cty.ObjectVal(o)})
	}
	for base, items := range instances {
		var res Resource
		if len(items) > 0 {
			res = items[0]
		} else {
			res = c.Collections[base]
		}
		group := groups
		if res.Data {
			group = dataGroups
		}
		if group[res.Type] == nil {
			group[res.Type] = map[string]cty.Value{}
		}
		switch res.InstanceKind {
		case "count":
			values := make([]cty.Value, len(items))
			for _, x := range items {
				i, _ := x.InstanceKey.AsBigFloat().Int64()
				values[i] = object(x)
			}
			group[res.Type][res.Name] = cty.TupleVal(values)
		case "each":
			values := map[string]cty.Value{}
			for _, x := range items {
				values[x.InstanceKey.AsString()] = object(x)
			}
			group[res.Type][res.Name] = cty.ObjectVal(values)
		default:
			if len(items) > 0 {
				group[res.Type][res.Name] = object(res)
			}
		}
	}
	root := map[string]cty.Value{}
	for typ, items := range groups {
		root[typ] = cty.ObjectVal(items)
	}
	ctx := &hcl.EvalContext{Variables: map[string]cty.Value{"resource": cty.ObjectVal(root), "var": cty.ObjectVal(c.Variables)}, Functions: map[string]function.Function{
		"secret": secretFunction(),
		"file":   fileFunction(),
		"upper":  stdlib.UpperFunc, "lower": stdlib.LowerFunc, "format": stdlib.FormatFunc, "join": stdlib.JoinFunc,
		"length": stdlib.LengthFunc, "concat": stdlib.ConcatFunc, "lookup": stdlib.LookupFunc, "merge": stdlib.MergeFunc,
		"keys": stdlib.KeysFunc, "values": stdlib.ValuesFunc, "sort": stdlib.SortFunc, "contains": stdlib.ContainsFunc,
		"jsonencode": stdlib.JSONEncodeFunc, "jsondecode": stdlib.JSONDecodeFunc,
		"toset":    stdlib.MakeToFunc(cty.Set(cty.DynamicPseudoType)),
		"tolist":   stdlib.MakeToFunc(cty.List(cty.DynamicPseudoType)),
		"tomap":    stdlib.MakeToFunc(cty.Map(cty.DynamicPseudoType)),
		"tostring": stdlib.MakeToFunc(cty.String), "tonumber": stdlib.MakeToFunc(cty.Number), "tobool": stdlib.MakeToFunc(cty.Bool),
	}}
	dataRoot := map[string]cty.Value{}
	for typ, items := range dataGroups {
		dataRoot[typ] = cty.ObjectVal(items)
	}
	ctx.Variables["data"] = cty.ObjectVal(dataRoot)
	for name, f := range c.Functions {
		ctx.Functions[name] = f
	}
	locals := map[string]cty.Value{}
	remaining := map[string]hcl.Expression{}
	var needLocal func([]hcl.Traversal)
	needLocal = func(traversals []hcl.Traversal) {
		for _, tr := range traversals {
			if tr.RootName() != "local" || len(tr) < 2 {
				continue
			}
			name, ok := tr[1].(hcl.TraverseAttr)
			if !ok {
				continue
			}
			if _, seen := remaining[name.Name]; seen {
				continue
			}
			if expr, ok := c.Locals[name.Name]; ok {
				remaining[name.Name] = expr
				needLocal(expr.Variables())
			}
		}
	}
	for _, expr := range r.Expressions {
		needLocal(expr.Variables())
	}
	for _, block := range r.Blocks {
		for _, expr := range blockExpressions(block) {
			needLocal(expr.Variables())
		}
	}
	for len(remaining) > 0 {
		names := []string{}
		for name, e := range remaining {
			ready := true
			for _, tr := range e.Variables() {
				if tr.RootName() == "local" && len(tr) > 1 {
					if a, ok := tr[1].(hcl.TraverseAttr); ok {
						if _, exists := locals[a.Name]; !exists {
							ready = false
						}
					}
				}
			}
			if ready {
				names = append(names, name)
			}
		}
		if len(names) == 0 {
			return nil, fmt.Errorf("unresolved local references")
		}
		sort.Strings(names)
		for _, name := range names {
			ctx.Variables["local"] = cty.ObjectVal(locals)
			v, d := remaining[name].Value(ctx)
			if d.HasErrors() {
				return nil, fmt.Errorf("invalid local %s", name)
			}
			locals[name] = v
			delete(remaining, name)
		}
	}
	ctx.Variables["local"] = cty.ObjectVal(locals)
	if r.InstanceKind == "count" {
		ctx.Variables["count"] = cty.ObjectVal(map[string]cty.Value{"index": r.InstanceKey})
	}
	if r.InstanceKind == "each" {
		ctx.Variables["each"] = cty.ObjectVal(map[string]cty.Value{"key": r.InstanceKey, "value": r.InstanceValue})
	}
	result := map[string]cty.Value{}
	for name, e := range r.Expressions {
		v, d := e.Value(ctx)
		if d.HasErrors() {
			return nil, fmt.Errorf("invalid expression %s.%s", r.Type+"."+r.Name, name)
		}
		result[name] = v
	}
	if len(specs) > 0 {
		blocks, err := evalBlocks(r.Blocks, specs[0], ctx)
		if err != nil {
			return nil, err
		}
		for name, value := range blocks {
			if _, exists := result[name]; exists {
				return nil, fmt.Errorf("duplicate field or block %s", name)
			}
			result[name] = value
		}
	} else if len(r.Blocks) > 0 {
		return nil, fmt.Errorf("unsupported nested blocks")
	}
	return result, nil
}
