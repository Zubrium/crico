package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	ctyjson "github.com/zclconf/go-cty/cty/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	config "github.com/Zubrium/crico/cli/domain"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/zclconf/go-cty/cty"
)

// SecretRef identifies a source. It never grants permission to send its value.
type SecretArgument struct {
	Source *SecretRef `json:"source,omitempty"`
	Value  any        `json:"value,omitempty"`
}
type SecretFunction struct {
	Service   string           `json:"service"`
	Name      string           `json:"name"`
	Arguments []SecretArgument `json:"arguments"`
}
type SecretRef struct {
	Function    *SecretFunction `json:"function,omitempty"`
	Kind        string          `json:"kind,omitempty"`
	Arguments   map[string]any  `json:"arguments,omitempty"`
	Provider    string          `json:"provider"`
	ID          string          `json:"id"`
	Service     string          `json:"service,omitempty"`
	Address     string          `json:"address,omitempty"`
	ResourceKey string          `json:"resource_key,omitempty"`
	Revision    string          `json:"revision,omitempty"`
	Output      string          `json:"output,omitempty"`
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
		v, err := e.resolveInputSecret(ctx, c, service, schema, schemas, project, source)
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

// resolveInputSecret resolves only in memory. The source and destination are
// authorized on every use, including when a sensitive function is involved.
func (e Engine) resolveInputSecret(ctx context.Context, c config.Config, recipient string, schema Schema, schemas map[string]Schema, project string, source SecretRef) (string, error) {
	if source.Function != nil {
		fn := source.Function
		service, ok := schemas[fn.Service]
		def, exists := service.Functions[fn.Name]
		if !ok || !exists || !sensitive(def.Result) || def.Result.Type != "string" || len(fn.Arguments) != len(def.Parameters) {
			return "", fmt.Errorf("invalid sensitive function")
		}
		if fn.Service != recipient && !transferAllowed(c, fn.Service, recipient) {
			return "", fmt.Errorf("sensitive transfer not authorized")
		}
		args := make([]any, len(fn.Arguments))
		for i, arg := range fn.Arguments {
			if sensitive(def.Parameters[i].Field) {
				if arg.Source == nil {
					return "", fmt.Errorf("sensitive argument requires a source")
				}
				v, err := e.resolveInputSecret(ctx, c, fn.Service, service, schemas, project, *arg.Source)
				if err != nil {
					return "", err
				}
				args[i] = v
			} else {
				if arg.Source != nil {
					return "", fmt.Errorf("sensitive argument cannot be public")
				}
				args[i] = arg.Value
			}
		}
		p := common(service, project)
		p["name"], p["args"], p["recipient_service_id"] = fn.Name, args, schema.ID
		var reply struct {
			Value string `json:"value"`
			Type  string `json:"type"`
		}
		if err := e.call(ctx, c, fn.Service, "functions.call", p, &reply); err != nil {
			return "", err
		}
		if reply.Type != "string" {
			return "", fmt.Errorf("invalid sensitive function result")
		}
		return reply.Value, nil
	}
	if source.Provider != "service" {
		return e.ResolveSecret(ctx, source)
	}
	if !transferAllowed(c, source.Service, recipient) && source.Service != recipient {
		return "", fmt.Errorf("sensitive transfer not authorized")
	}
	from, ok := schemas[source.Service]
	if !ok || source.Kind != "data" && (source.ResourceKey == "" || source.Revision == "") {
		return "", fmt.Errorf("invalid sensitive source")
	}
	p := common(from, project)
	p["name"], p["recipient_service_id"] = source.Output, schema.ID
	method := "outputs.read"
	if source.Kind == "data" {
		method = "data.read"
		parts := strings.SplitN(source.Address, ".", 3)
		if len(parts) != 3 {
			return "", fmt.Errorf("invalid data source")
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
	if err := e.call(ctx, c, source.Service, method, p, &reply); err != nil {
		return "", err
	}
	if source.Kind == "data" {
		found := false
		for _, path := range reply.Paths {
			if path == source.Output {
				found = true
			}
		}
		value, ok := reply.Values[source.Output].(string)
		if !found || !ok {
			return "", fmt.Errorf("invalid sensitive data output")
		}
		return value, nil
	}
	if !reply.Sensitive || reply.Type != "string" {
		return "", fmt.Errorf("invalid sensitive output")
	}
	return reply.Value, nil
}
func transferAllowed(c config.Config, from, to string) bool {
	for _, t := range c.Settings.SensitiveTransfers {
		if t.From == from && t.To == to {
			return true
		}
	}
	return false
}

// sensitiveExpression records source identities and public literals only.
func sensitiveExpression(expr hcl.Expression, index map[string]indexedBinding, schemas map[string]Schema) (SecretRef, bool) {
	if ref, ok := serviceSecret(expr, index, schemas); ok {
		return ref, true
	}
	call, ok := expr.(*hclsyntax.FunctionCallExpr)
	if !ok {
		return SecretRef{}, false
	}
	service, name, ok := strings.Cut(call.Name, "::")
	if !ok {
		return SecretRef{}, false
	}
	def, ok := schemas[service].Functions[name]
	if !ok || !sensitive(def.Result) || len(call.Args) != len(def.Parameters) || call.ExpandFinal {
		return SecretRef{}, false
	}
	fn := &SecretFunction{Service: service, Name: name}
	for i, arg := range call.Args {
		if sensitive(def.Parameters[i].Field) {
			ref, ok := sensitiveExpression(arg, index, schemas)
			if !ok {
				return SecretRef{}, false
			}
			fn.Arguments = append(fn.Arguments, SecretArgument{Source: &ref})
		} else {
			v, diags := arg.Value(nil)
			if diags.HasErrors() || !v.IsWhollyKnown() || v.ContainsMarked() || v.IsNull() {
				return SecretRef{}, false
			}
			b, err := ctyjson.Marshal(v, v.Type())
			var value any
			if err != nil || json.Unmarshal(b, &value) != nil {
				return SecretRef{}, false
			}
			fn.Arguments = append(fn.Arguments, SecretArgument{Value: value})
		}
	}
	return SecretRef{Provider: "function", Function: fn}, true
}
func prepareSecretSource(source SecretRef, confirmed map[string]bool, data map[string]map[string]any) (SecretRef, bool) {
	if source.Function != nil {
		fn := *source.Function
		fn.Arguments = append([]SecretArgument(nil), fn.Arguments...)
		for i, arg := range fn.Arguments {
			if arg.Source == nil {
				continue
			}
			ref, ok := prepareSecretSource(*arg.Source, confirmed, data)
			if !ok {
				return source, false
			}
			fn.Arguments[i].Source = &ref
		}
		source.Function = &fn
		return source, true
	}
	if !confirmed[source.Address] {
		return source, false
	}
	if source.Kind == "data" {
		source.Arguments = data[source.Address]
	}
	return source, true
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
			return "", &ConfigError{Reason: "unknown secret provider"}
		}
		value, err := provider.Resolve(ctx, ref)
		if err != nil {
			return "", fmt.Errorf("secret source unavailable")
		}
		return value, nil
	}
}
