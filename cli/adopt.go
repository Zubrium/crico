package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/zclconf/go-cty/cty"
	ctyjson "github.com/zclconf/go-cty/cty/json"
)

func (e Engine) AdoptPlan(ctx context.Context, service, address, key, revision string) (Report, error) {
	c, r, err := e.discover(ctx)
	if err != nil {
		return r, err
	}
	r.Mode = "adopt"
	if err = e.verifyManifest(r, false); err != nil {
		return r, err
	}
	s, ok := r.Schemas[service]
	if !ok || key == "" || revision == "" {
		return r, fmt.Errorf("service, key and revision required")
	}
	typ, name, ok := strings.Cut(address, ".")
	if !ok || name == "" || s.Resources[typ].Type != typ {
		return r, fmt.Errorf("invalid resource address")
	}
	found := false
	for _, res := range c.Resources {
		if !res.Action && res.Address() == address && res.Service == service {
			found = true
		}
	}
	if !found {
		return r, fmt.Errorf("declare the resource in HCL before adoption")
	}
	p := common(s, r.Project)
	p["address"] = address
	p["resource_key"] = key
	p["revision"] = revision
	p["desired"] = map[string]any{"kind": "adopt"}
	var result planned
	if err = e.call(ctx, c, service, "changes.plan", p, &result); err != nil {
		return r, err
	}
	if result.Change != "adopt" || result.Key != key || result.Revision == nil || *result.Revision != revision {
		return r, fmt.Errorf("invalid adoption plan")
	}
	r.Steps = []Step{{Service: service, Address: address, Change: "adopt", ResourceKey: key, Revision: result.Revision, PreventDestroy: result.Protected}}
	if err = e.evaluatePolicies(ctx, c, &r); err != nil {
		return r, err
	}
	return r, nil
}

// Import exports a product object as HCL without creating a management binding.
func (e Engine) Import(ctx context.Context, service, address, key string) (string, error) {
	c, s, err := e.service(ctx, service)
	if err != nil {
		return "", err
	}
	typ, name, ok := strings.Cut(address, ".")
	if !ok || name == "" || s.Resources[typ].Type != typ {
		return "", fmt.Errorf("invalid resource address")
	}
	p := common(s, c.Project)
	p["address"] = address
	p["resource_key"] = key
	var result struct {
		Fields map[string]any `json:"fields"`
	}
	if err = e.call(ctx, c, service, "resources.export", p, &result); err != nil {
		return "", err
	}
	f := hclwrite.NewEmptyFile()
	block := f.Body().AppendNewBlock("resource", []string{typ, name})
	block.Body().SetAttributeValue("service", cty.StringVal(service))
	names := make([]string, 0, len(result.Fields))
	for k := range result.Fields {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		raw, err := json.Marshal(result.Fields[k])
		if err != nil {
			return "", fmt.Errorf("invalid exported field %s: %w", k, err)
		}
		typ, err := ctyjson.ImpliedType(raw)
		if err != nil {
			return "", fmt.Errorf("invalid exported field %s: %w", k, err)
		}
		v, err := ctyjson.Unmarshal(raw, typ)
		if err != nil {
			return "", fmt.Errorf("invalid exported field %s: %w", k, err)
		}
		block.Body().SetAttributeValue(k, v)
	}
	return string(f.Bytes()), nil
}
