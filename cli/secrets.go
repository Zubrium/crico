package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Zubrium/crico/cli/internal/config"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/zclconf/go-cty/cty"
)

// SecretRef identifies a source. It never grants permission to send its value.
type SecretRef struct {
	Kind        string         `json:"kind,omitempty"`
	Arguments   map[string]any `json:"arguments,omitempty"`
	Provider    string         `json:"provider"`
	ID          string         `json:"id"`
	Service     string         `json:"service,omitempty"`
	Address     string         `json:"address,omitempty"`
	ResourceKey string         `json:"resource_key,omitempty"`
	Revision    string         `json:"revision,omitempty"`
	Output      string         `json:"output,omitempty"`
}
type SecretBinding struct {
	Source  SecretRef `json:"source"`
	Binding string    `json:"binding"`
}
type SecretProvider interface {
	Resolve(context.Context, SecretRef) (string, error)
}
type SecretProviderFunc func(context.Context, SecretRef) (string, error)

func (e Engine) bindSecrets(ctx context.Context, c config.Config, service string, schema Schema, schemas map[string]Schema, project, address string, sources map[string]SecretRef, expected map[string]SecretBinding) (map[string]any, map[string]SecretBinding, error) {
	values := map[string]any{}
	if len(sources) == 0 {
		return values, nil, nil
	}
	for name, source := range sources {
		var v string
		var err error
		if source.Provider == "service" {
			allowed := false
			for _, transfer := range c.Settings.SensitiveTransfers {
				if transfer.From == source.Service && transfer.To == service {
					allowed = true
				}
			}
			from, ok := schemas[source.Service]
			if !allowed || !ok || source.Kind != "data" && (source.ResourceKey == "" || source.Revision == "") {
				return nil, nil, fmt.Errorf("sensitive transfer not authorized")
			}
			p := common(from, project)
			p["name"], p["recipient_service_id"] = source.Output, schema.ID
			method := "outputs.read"
			if source.Kind == "data" {
				method = "data.read"
				parts := strings.SplitN(source.Address, ".", 3)
				if len(parts) != 3 {
					return nil, nil, fmt.Errorf("invalid data source")
				}
				p["address"], p["type"], p["arguments"] = source.Address, parts[1], source.Arguments
			} else {
				p["resource_key"], p["revision"] = source.ResourceKey, source.Revision
			}
			var reply struct {
				Value     string         `json:"value"`
				Type      string         `json:"type"`
				Sensitive bool           `json:"sensitive"`
				Values    map[string]any `json:"values"`
				Paths     []string       `json:"sensitive_paths"`
			}
			if err = e.call(ctx, c, source.Service, method, p, &reply); err == nil {
				if source.Kind == "data" {
					found := false
					for _, path := range reply.Paths {
						if path == source.Output {
							found = true
						}
					}
					var ok bool
					v, ok = reply.Values[source.Output].(string)
					if !found || !ok {
						return nil, nil, fmt.Errorf("invalid sensitive data output")
					}
				} else {
					if !reply.Sensitive || reply.Type != "string" {
						return nil, nil, fmt.Errorf("invalid sensitive output")
					}
					v = reply.Value
				}
			}
		} else {
			v, err = e.ResolveSecret(ctx, source)
		}
		if err != nil {
			return nil, nil, err
		}
		values[name] = v
	}
	p := common(schema, project)
	p["address"], p["inputs"] = address, values
	var reply struct {
		Bindings map[string]string `json:"bindings"`
	}
	if err := e.call(ctx, c, service, "secrets.bind", p, &reply); err != nil {
		return nil, nil, err
	}
	bindings := map[string]SecretBinding{}
	for name, source := range sources {
		if reply.Bindings[name] == "" {
			return nil, nil, fmt.Errorf("invalid secret binding")
		}
		bindings[name] = SecretBinding{Source: source, Binding: reply.Bindings[name]}
	}
	if expected != nil && !sameJSON(expected, bindings) {
		return nil, nil, fmt.Errorf("secret binding changed; build a new plan")
	}
	return values, bindings, nil
}

// serviceSecret accepts a direct resource output reference only. The receiver
// must be explicitly permitted in crico.yaml and the source must be confirmed.
func serviceSecret(expr hcl.Expression, index map[string]indexedBinding, schemas map[string]Schema) (SecretRef, bool) {
	var ref SecretRef
	if expr == nil {
		return ref, false
	}
	t, d := hcl.AbsTraversalForExpr(expr)
	if d.HasErrors() || (t.RootName() != "resource" && t.RootName() != "data") {
		return ref, false
	}
	data := t.RootName() == "data"
	if data && len(t) != 4 && len(t) != 5 || !data && len(t) != 5 && len(t) != 6 {
		return ref, false
	}
	typ, ok := t[1].(hcl.TraverseAttr)
	name, ok2 := t[2].(hcl.TraverseAttr)
	if !ok || !ok2 {
		return ref, false
	}
	addr := typ.Name + "." + name.Name
	if data {
		addr = "data." + addr
	}
	pos := 3
	if !data && len(t) == 6 || data && len(t) == 5 {
		i, ok := t[3].(hcl.TraverseIndex)
		if !ok || !i.Key.IsKnown() || i.Key.IsNull() || i.Key.Type() != cty.String && i.Key.Type() != cty.Number {
			return ref, false
		}
		addr += "[" + string(hclwrite.TokensForValue(i.Key).Bytes()) + "]"
		pos++
	}
	if data {
		field, ok := t[pos].(hcl.TraverseAttr)
		b, found := index[addr]
		if !ok || !found {
			return ref, false
		}
		def, found := schemas[b.Service].DataSources[typ.Name].Outputs[field.Name]
		if !found || !sensitive(def) || def.Type != "string" {
			return ref, false
		}
		return SecretRef{Provider: "service", Kind: "data", Service: b.Service, Address: addr, Output: field.Name}, true
	}
	outputs, ok := t[pos].(hcl.TraverseAttr)
	field, ok2 := t[pos+1].(hcl.TraverseAttr)
	b, found := index[addr]
	if !ok || !ok2 || outputs.Name != "outputs" || !found {
		return ref, false
	}
	def, found := schemas[b.Service].Resources[typ.Name].Outputs[field.Name]
	if !found || !sensitive(def) || def.Type != "string" {
		return ref, false
	}
	return SecretRef{Provider: "service", Service: b.Service, Address: addr, ResourceKey: b.Binding.Key, Revision: b.Binding.Revision, Output: field.Name}, true
}

func (f SecretProviderFunc) Resolve(ctx context.Context, ref SecretRef) (string, error) {
	return f(ctx, ref)
}

// ResolveSecret resolves ENV, File, or an explicitly registered provider.
// File reads are confined to the project and explicitly allowed directories.
func (e Engine) ResolveSecret(ctx context.Context, ref SecretRef) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	switch strings.ToLower(ref.Provider) {
	case "env":
		value, ok := os.LookupEnv(ref.ID)
		if !ok || ref.ID == "" {
			return "", fmt.Errorf("secret source unavailable")
		}
		return value, nil
	case "file":
		if ref.ID == "" {
			return "", fmt.Errorf("secret source unavailable")
		}
		root, err := filepath.Abs(e.Dir)
		if err != nil {
			return "", fmt.Errorf("secret source unavailable")
		}
		path := ref.ID
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		path, err = filepath.EvalSymlinks(path)
		if err != nil {
			return "", fmt.Errorf("secret source unavailable")
		}
		roots := append([]string{root}, e.SecretDirs...)
		for _, allowed := range roots {
			allowed, err = filepath.Abs(allowed)
			if err != nil {
				continue
			}
			allowed, err = filepath.EvalSymlinks(allowed)
			if err != nil {
				continue
			}
			rel, err := filepath.Rel(allowed, path)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
				continue
			}
			dir, err := os.OpenRoot(allowed)
			if err != nil {
				continue
			}
			file, err := dir.Open(rel)
			if err != nil {
				dir.Close()
				continue
			}
			info, err := file.Stat()
			if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
				file.Close()
				dir.Close()
				return "", fmt.Errorf("secret source unavailable")
			}
			data, err := io.ReadAll(io.LimitReader(file, 1<<20+1))
			file.Close()
			dir.Close()
			if err != nil || len(data) > 1<<20 {
				return "", fmt.Errorf("secret source unavailable")
			}
			return string(data), nil
		}
		return "", fmt.Errorf("secret path outside allowed directories")
	default:
		provider, ok := e.SecretProviders[ref.Provider]
		if !ok || provider == nil {
			return "", fmt.Errorf("unknown secret provider")
		}
		value, err := provider.Resolve(ctx, ref)
		if err != nil {
			return "", fmt.Errorf("secret source unavailable")
		}
		return value, nil
	}
}
