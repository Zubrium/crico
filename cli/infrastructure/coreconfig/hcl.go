package coreconfig

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"encoding/json"
	d "github.com/Zubrium/crico/cli/domain/coreconfig"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/function"
	ctyjson "github.com/zclconf/go-cty/cty/json"
)

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
var envPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Environment reads a selected dotenv file as data. Process variables are
// available only when explicitly enabled. No shell expansion is performed.
func Environment(path string, process bool) (map[string]string, error) {
	out := map[string]string{}
	if path != "" {
		f, e := os.Open(path)
		if e != nil {
			return nil, errors.New("cannot open env file")
		}
		defer f.Close()
		scan := bufio.NewScanner(f)
		scan.Buffer(make([]byte, 4096), 1<<20)
		for line := 1; scan.Scan(); line++ {
			s := strings.TrimSpace(scan.Text())
			if s == "" || strings.HasPrefix(s, "#") {
				continue
			}
			s = strings.TrimPrefix(s, "export ")
			key, val, ok := strings.Cut(s, "=")
			key = strings.TrimSpace(key)
			val = strings.TrimSpace(val)
			if !ok || !envPattern.MatchString(key) {
				return nil, fmt.Errorf("invalid env file at line %d", line)
			}
			if len(val) > 0 && val[0] == '"' {
				v, e := strconv.Unquote(val)
				if e != nil {
					return nil, fmt.Errorf("invalid env file at line %d", line)
				}
				val = v
			} else if len(val) > 0 && val[0] == '\'' {
				if len(val) < 2 || val[len(val)-1] != '\'' {
					return nil, fmt.Errorf("invalid env file at line %d", line)
				}
				val = val[1 : len(val)-1]
			} else if i := strings.Index(val, " #"); i >= 0 {
				val = strings.TrimSpace(val[:i])
			}
			if _, exists := out[key]; exists {
				return nil, fmt.Errorf("duplicate env key at line %d", line)
			}
			out[key] = val
		}
		if scan.Err() != nil {
			return nil, errors.New("cannot read env file")
		}
	}
	if process {
		for _, entry := range os.Environ() {
			k, v, ok := strings.Cut(entry, "=")
			if ok {
				out[k] = v
			}
		}
	}
	return out, nil
}

type Source struct {
	Resources []d.Resource
	Ranges    map[string]hcl.Range
}

func (s Source) Location(address, path string) string {
	if r, ok := s.Ranges[address+"."+path]; ok {
		return r.String()
	}
	if r, ok := s.Ranges[address]; ok {
		return r.String()
	}
	return ""
}
func Load(path string, desc d.Description, env map[string]string) (Source, error) {
	out := Source{Ranges: map[string]hcl.Range{}}
	b, e := os.ReadFile(path)
	if e != nil {
		return out, errors.New("cannot read HCL")
	}
	return parseHCL(filepath.Base(path), b, desc, env)
}

func parseHCL(name string, b []byte, desc d.Description, env map[string]string) (Source, error) {
	out := Source{Ranges: map[string]hcl.Range{}}
	f, diags := hclsyntax.ParseConfig(b, name, hcl.Pos{Line: 1, Column: 1})
	if diags.HasErrors() {
		return out, locationError("invalid HCL", diags[0].Subject)
	}
	body := f.Body.(*hclsyntax.Body)
	if len(body.Attributes) > 0 {
		return out, errors.New("unexpected top-level attribute")
	}
	seen := map[string]bool{}
	for _, block := range body.Blocks {
		if block.Type != "resource" || len(block.Labels) != 2 || !namePattern.MatchString(block.Labels[0]) || !namePattern.MatchString(block.Labels[1]) {
			return out, locationError("invalid resource", &block.TypeRange)
		}
		typ, name := block.Labels[0], block.Labels[1]
		address := typ + "." + name
		desc, ok := desc.Resources[typ]
		if !ok || seen[address] {
			return out, locationError("unknown or duplicate resource", &block.TypeRange)
		}
		seen[address] = true
		out.Ranges[address] = block.Range()
		q := d.Resource{Address: address, Desired: map[string]any{}, Dependencies: []string{}}
		deps := map[string]bool{}
		for key, a := range block.Body.Attributes {
			out.Ranges[address+"."+key] = a.Range()
			switch key {
			case "intent":
				v, di := a.Expr.Value(nil)
				if di.HasErrors() || v.Type() != cty.String || v.IsNull() || !v.IsKnown() {
					return out, locationError("invalid intent", &a.SrcRange)
				}
				q.Intent = v.AsString()
				if q.Intent != "manage" && q.Intent != "adopt" && q.Intent != "delete" {
					return out, locationError("invalid intent", &a.SrcRange)
				}
			case "depends_on":
				list, ok := a.Expr.(*hclsyntax.TupleConsExpr)
				if !ok {
					return out, locationError("invalid depends_on", &a.SrcRange)
				}
				for _, expr := range list.Exprs {
					addr, _, ok := traversal(expr, false)
					if !ok {
						return out, locationError("invalid dependency", &a.SrcRange)
					}
					deps[addr] = true
				}
			default:
				field, ok := desc.Fields[key]
				if !ok || field.Block {
					return out, locationError("unknown attribute", &a.SrcRange)
				}
				v, ref, e := value(a.Expr, env)
				if e != nil {
					return out, locationError("invalid value", &a.SrcRange)
				}
				if ref != "" {
					deps[ref] = true
				}
				collect(v, deps)
				q.Desired[key] = v
			}
		}
		if q.Intent == "" {
			return out, locationError("intent is required", &block.TypeRange)
		}
		for _, nested := range block.Body.Blocks {
			field, ok := desc.Fields[nested.Type]
			if !ok || !field.Block || len(nested.Labels) > 0 {
				return out, locationError("invalid block", &nested.TypeRange)
			}
			v, err := object(nested.Body, field, env, deps)
			if err != nil {
				return out, locationError("invalid block value", &nested.TypeRange)
			}
			if field.Type == "list" {
				old, _ := q.Desired[nested.Type].([]any)
				q.Desired[nested.Type] = append(old, v)
			} else {
				if _, exists := q.Desired[nested.Type]; exists {
					return out, locationError("duplicate block", &nested.TypeRange)
				}
				q.Desired[nested.Type] = v
			}
		}
		for dep := range deps {
			q.Dependencies = append(q.Dependencies, dep)
		}
		sortStrings(q.Dependencies)
		out.Resources = append(out.Resources, q)
	}
	return out, nil
}
func object(b *hclsyntax.Body, f d.Field, env map[string]string, deps map[string]bool) (map[string]any, error) {
	if f.Type == "list" {
		if f.Element == nil {
			return nil, errors.New("invalid block schema")
		}
		f = *f.Element
	}
	if f.Type != "object" {
		return nil, errors.New("invalid block schema")
	}
	out := map[string]any{}
	for k, a := range b.Attributes {
		child, ok := f.Fields[k]
		if !ok || child.Block {
			return nil, errors.New("unknown field")
		}
		v, ref, e := value(a.Expr, env)
		if e != nil {
			return nil, e
		}
		if ref != "" {
			deps[ref] = true
		}
		collect(v, deps)
		out[k] = v
	}
	for _, block := range b.Blocks {
		child, ok := f.Fields[block.Type]
		if !ok || !child.Block || len(block.Labels) > 0 {
			return nil, errors.New("invalid nested block")
		}
		v, e := object(block.Body, child, env, deps)
		if e != nil {
			return nil, e
		}
		if child.Type == "list" {
			old, _ := out[block.Type].([]any)
			out[block.Type] = append(old, v)
		} else {
			if _, ok := out[block.Type]; ok {
				return nil, errors.New("duplicate nested block")
			}
			out[block.Type] = v
		}
	}
	return out, nil
}
func traversal(expr hcl.Expression, output bool) (string, string, bool) {
	tr, di := hcl.AbsTraversalForExpr(expr)
	n := 3
	if output {
		n = 4
	}
	if di.HasErrors() || len(tr) != n || tr.RootName() != "resource" {
		return "", "", false
	}
	parts := []string{}
	for _, part := range tr[1:] {
		a, ok := part.(hcl.TraverseAttr)
		if !ok || !namePattern.MatchString(a.Name) {
			return "", "", false
		}
		parts = append(parts, a.Name)
	}
	if output {
		return parts[0] + "." + parts[1], parts[2], true
	}
	return parts[0] + "." + parts[1], "", true
}
func value(expr hcl.Expression, env map[string]string) (any, string, error) {
	if a, k, ok := traversal(expr, true); ok {
		return map[string]any{"$ref": a + "." + k}, a, nil
	}
	if tuple, ok := expr.(*hclsyntax.TupleConsExpr); ok {
		a := make([]any, 0, len(tuple.Exprs))
		for _, item := range tuple.Exprs {
			v, _, e := value(item, env)
			if e != nil {
				return nil, "", e
			}
			a = append(a, v)
		}
		return a, "", nil
	}
	if object, ok := expr.(*hclsyntax.ObjectConsExpr); ok {
		m := map[string]any{}
		for _, item := range object.Items {
			key, di := item.KeyExpr.Value(nil)
			if di.HasErrors() || key.IsNull() || !key.IsKnown() || key.Type() != cty.String {
				return nil, "", errors.New("invalid object key")
			}
			if _, exists := m[key.AsString()]; exists {
				return nil, "", errors.New("duplicate object key")
			}
			v, _, e := value(item.ValueExpr, env)
			if e != nil {
				return nil, "", e
			}
			m[key.AsString()] = v
		}
		return m, "", nil
	}
	fn := function.New(&function.Spec{Params: []function.Parameter{{Name: "key", Type: cty.String}}, Type: function.StaticReturnType(cty.String), Impl: func(args []cty.Value, _ cty.Type) (cty.Value, error) {
		v, ok := env[args[0].AsString()]
		if !ok {
			return cty.NilVal, errors.New("missing secret")
		}
		return cty.StringVal(v), nil
	}})
	v, di := expr.Value(&hcl.EvalContext{Functions: map[string]function.Function{"secret": fn}})
	if di.HasErrors() || !v.IsKnown() || v.IsNull() {
		return nil, "", errors.New("invalid expression")
	}
	b, e := ctyjson.Marshal(v, v.Type())
	if e != nil {
		return nil, "", e
	}
	var result any
	if json.Unmarshal(b, &result) != nil {
		return nil, "", errors.New("invalid value")
	}
	return result, "", nil
}
func locationError(message string, r *hcl.Range) error {
	if r == nil {
		return errors.New(message)
	}
	return fmt.Errorf("%s at %s", message, r.String())
}
func sortStrings(a []string) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}

func collect(v any, deps map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		if ref, ok := x["$ref"].(string); ok && len(x) == 1 {
			parts := strings.Split(ref, ".")
			if len(parts) == 3 {
				deps[parts[0]+"."+parts[1]] = true
			}
			return
		}
		for _, v := range x {
			collect(v, deps)
		}
	case []any:
		for _, v := range x {
			collect(v, deps)
		}
	}
}
