package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

func constant(e hcl.Expression) (cty.Value, error) {
	v, d := e.Value(nil)
	if d.HasErrors() || !v.IsKnown() || v.IsNull() {
		return cty.NilVal, fmt.Errorf("expected a known value at %s", e.Range())
	}
	return v, nil
}
func stringValue(e hcl.Expression) (string, error) {
	v, err := constant(e)
	if err != nil || v.Type() != cty.String {
		return "", fmt.Errorf("expected string at %s", e.Range())
	}
	return v.AsString(), nil
}
func boolValue(e hcl.Expression) (bool, error) {
	v, err := constant(e)
	if err != nil || v.Type() != cty.Bool {
		return false, fmt.Errorf("expected bool at %s", e.Range())
	}
	return v.True(), nil
}
func address(e hcl.Expression) (string, error) {
	t, d := hcl.AbsTraversalForExpr(e)
	if d.HasErrors() || len(t) < 3 || len(t) > 4 || (t.RootName() != "resource" && t.RootName() != "data") {
		return "", fmt.Errorf("invalid resource reference at %s", e.Range())
	}
	a, ok := t[1].(hcl.TraverseAttr)
	if !ok {
		return "", fmt.Errorf("invalid address")
	}
	b, ok := t[2].(hcl.TraverseAttr)
	if !ok {
		return "", fmt.Errorf("invalid address")
	}
	result := a.Name + "." + b.Name
	if t.RootName() == "data" {
		result = "data." + result
	}
	if len(t) == 4 {
		i, ok := t[3].(hcl.TraverseIndex)
		if !ok || !i.Key.IsKnown() || i.Key.IsNull() || i.Key.Type() != cty.String && i.Key.Type() != cty.Number {
			return "", fmt.Errorf("invalid instance index")
		}
		result += indexSuffix(i.Key)
	}
	return result, nil
}
func parseSource(path string, src []byte, c *Config, seen map[string]bool) error {
	var err error
	f, d := hclsyntax.ParseConfig(src, filepath.Base(path), hcl.Pos{Line: 1, Column: 1})
	if d.HasErrors() {
		return fmt.Errorf("invalid HCL: %s", filepath.Base(path))
	}
	body := f.Body.(*hclsyntax.Body)
	if len(body.Attributes) > 0 {
		return fmt.Errorf("unexpected top-level attribute in %s", path)
	}
	for _, b := range body.Blocks {
		switch b.Type {
		case "project":
			if len(b.Labels) != 1 || b.Labels[0] == "" || c.Project != "" || len(b.Body.Attributes) > 0 || len(b.Body.Blocks) > 0 {
				return fmt.Errorf("expected one project")
			}
			c.Project = b.Labels[0]
		case "service":
			if len(b.Labels) != 1 || b.Labels[0] == "" || c.Services[b.Labels[0]].Name != "" || len(b.Body.Blocks) > 0 {
				return fmt.Errorf("invalid service")
			}
			name := b.Labels[0]
			a, ok := b.Body.Attributes["schema_version"]
			if !ok {
				return fmt.Errorf("missing schema_version")
			}
			version, err := stringValue(a.Expr)
			if err != nil || version == "" {
				return fmt.Errorf("invalid service %s", name)
			}
			conn := Connection{}
			for key, attr := range b.Body.Attributes {
				if key == "schema_version" {
					continue
				}
				value, err := stringValue(attr.Expr)
				if err != nil {
					return err
				}
				switch key {
				case "timeout":
					conn.Timeout = value
				case "socket":
					conn.Socket = value
				case "url":
					conn.URL = value
				case "token_env":
					conn.TokenEnv = value
				case "recipient_service_id":
					conn.RecipientServiceID = value
				case "credential_address":
					conn.CredentialAddress = value
				case "ca_file":
					conn.CAFile = value
				case "basic_user_env":
					conn.BasicUserEnv = value
				case "basic_password_env":
					conn.BasicPasswordEnv = value
				case "api_key_env":
					conn.APIKeyEnv = value
				case "api_key_header":
					conn.APIKeyHeader = value
				case "client_cert_file":
					conn.ClientCertFile = value
				case "client_key_file":
					conn.ClientKeyFile = value
				case "auth_provider":
					conn.AuthProvider = value
				case "credential_id":
					conn.CredentialID = value
				default:
					return fmt.Errorf("unknown connection setting %s", key)
				}
			}
			c.Services[name] = Service{Name: name, Version: version, Connection: conn}
		case "resource", "action", "data":
			if len(b.Labels) != 2 || b.Labels[0] == "" || b.Labels[1] == "" {
				return fmt.Errorf("invalid resource labels")
			}
			r := Resource{Source: b.TypeRange, DependencyRanges: map[string]hcl.Range{}, Action: b.Type == "action", Data: b.Type == "data", Type: b.Labels[0], Name: b.Labels[1], Values: map[string]cty.Value{}, Expressions: map[string]hcl.Expression{}}
			key := r.Address()
			if seen[key] {
				return fmt.Errorf("duplicate resource %s", key)
			}
			seen[key] = true
			for name, a := range b.Body.Attributes {
				switch name {
				case "service":
					r.Service, err = stringValue(a.Expr)
				case "count":
					r.Count = a.Expr
				case "for_each":
					r.ForEach = a.Expr
				case "depends_on":
					var exprs []hcl.Expression
					exprs, d = hcl.ExprList(a.Expr)
					if d.HasErrors() {
						return fmt.Errorf("invalid depends_on in %s", key)
					}
					for _, e := range exprs {
						var dep string
						dep, err = address(e)
						if err != nil {
							return err
						}
						r.Dependencies = append(r.Dependencies, dep)
						r.DependencyRanges[dep] = e.Range()
					}
				default:
					r.Expressions[name] = a.Expr
					if v, d := a.Expr.Value(nil); !d.HasErrors() {
						r.Values[name] = v
					}
				}
				if err != nil {
					return err
				}
			}
			hasLifecycle := false
			for _, block := range b.Body.Blocks {
				if r.Action || r.Data {
					return fmt.Errorf("unsupported action block %s", block.Type)
				}
				if block.Type != "lifecycle" {
					r.Blocks = append(r.Blocks, block)
					continue
				}
				if hasLifecycle {
					return fmt.Errorf("duplicate lifecycle at %s", block.TypeRange)
				}
				hasLifecycle = true
				if len(block.Labels) > 0 || len(block.Body.Blocks) > 0 {
					return fmt.Errorf("invalid lifecycle in %s", key)
				}
				for name, a := range block.Body.Attributes {
					switch name {
					case "prevent_destroy":
						v, e := boolValue(a.Expr)
						err = e
						r.Lifecycle.PreventDestroy = &v
					case "create_before_destroy":
						r.Lifecycle.CreateBeforeDestroy, err = boolValue(a.Expr)
					case "ignore_changes":
						var exprs []hcl.Expression
						exprs, d = hcl.ExprList(a.Expr)
						if d.HasErrors() {
							return fmt.Errorf("invalid ignore_changes")
						}
						for _, e := range exprs {
							var path string
							path, err = stringValue(e)
							if err != nil {
								return err
							}
							r.Lifecycle.IgnoreChanges = append(r.Lifecycle.IgnoreChanges, path)
						}
					default:
						return fmt.Errorf("unknown lifecycle setting %s", name)
					}
					if err != nil {
						return err
					}
				}
			}
			c.Resources = append(c.Resources, r)
		case "variable":
			if len(b.Labels) != 1 || len(b.Body.Blocks) > 0 {
				return fmt.Errorf("invalid variable")
			}
			name := b.Labels[0]
			if _, ok := c.Variables[name]; ok {
				return fmt.Errorf("duplicate variable %s", name)
			}
			a, ok := b.Body.Attributes["default"]
			if !ok || len(b.Body.Attributes) != 1 {
				return fmt.Errorf("variable %s requires a default", name)
			}
			v, err := constant(a.Expr)
			if err != nil {
				return err
			}
			if raw, ok := os.LookupEnv("CRICO_VAR_" + name); ok {
				if v.Type() == cty.String {
					v = cty.StringVal(raw)
				} else {
					expr, d := hclsyntax.ParseExpression([]byte(raw), "environment", hcl.Pos{Line: 1, Column: 1})
					if d.HasErrors() {
						return fmt.Errorf("invalid variable %s", name)
					}
					v, err = constant(expr)
					if err != nil {
						return err
					}
				}
			}
			c.Variables[name] = v
		case "locals":
			if len(b.Labels) > 0 || len(b.Body.Blocks) > 0 {
				return fmt.Errorf("invalid locals")
			}
			for name, a := range b.Body.Attributes {
				if _, ok := c.Locals[name]; ok {
					return fmt.Errorf("duplicate local %s", name)
				}
				c.Locals[name] = a.Expr
			}
		case "moved":
			if len(b.Labels) != 0 || len(b.Body.Blocks) != 0 || len(b.Body.Attributes) != 2 {
				return fmt.Errorf("invalid moved block")
			}
			from, ok := b.Body.Attributes["from"]
			if !ok {
				return fmt.Errorf("missing moved.from")
			}
			to, ok := b.Body.Attributes["to"]
			if !ok {
				return fmt.Errorf("missing moved.to")
			}
			src, err := address(from.Expr)
			if err != nil {
				return err
			}
			dst, err := address(to.Expr)
			if err != nil {
				return err
			}
			for _, attr := range []*hclsyntax.Attribute{from, to} {
				tr, _ := hcl.AbsTraversalForExpr(attr.Expr)
				if tr.RootName() != "resource" {
					return fmt.Errorf("moved requires resource references at %s", attr.Range())
				}
			}
			if src == dst {
				return fmt.Errorf("moved addresses must differ")
			}
			c.Moves = append(c.Moves, Move{From: src, To: dst})
		case "policy":
			if len(b.Labels) != 1 || len(b.Body.Blocks) > 0 {
				return fmt.Errorf("invalid policy")
			}
			p := Policy{Name: b.Labels[0]}
			for name, a := range b.Body.Attributes {
				switch name {
				case "prevent_destroy":
					p.PreventDestroy, err = boolValue(a.Expr)
				case "require_approval":
					p.RequireApproval, err = boolValue(a.Expr)
				case "max_deletions":
					var v cty.Value
					v, err = constant(a.Expr)
					if err == nil && v.Type() == cty.Number {
						n, acc := v.AsBigFloat().Int64()
						if acc != 0 || n < 0 || n > int64(^uint(0)>>1) {
							return fmt.Errorf("invalid max_deletions")
						}
						i := int(n)
						p.MaxDeletions = &i
					} else if err == nil {
						return fmt.Errorf("invalid max_deletions")
					}
				default:
					return fmt.Errorf("unknown policy setting %s", name)
				}
				if err != nil {
					return err
				}
			}
			c.Policies = append(c.Policies, p)
		default:
			return fmt.Errorf("unsupported block %s in %s", b.Type, path)
		}
	}
	return nil
}
