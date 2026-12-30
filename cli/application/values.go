package cli

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	config "github.com/Zubrium/crico/cli/domain"
	"github.com/zclconf/go-cty/cty"
)

func outputType(f Field) (cty.Type, error) { return fieldType(f) }
func initialOutputs(c config.Config, r Report) (map[string]map[string]cty.Value, error) {
	out := map[string]map[string]cty.Value{}
	for _, res := range c.Resources {
		if res.Action {
			continue
		}
		addr := res.Address()
		fields := map[string]cty.Value{}
		def := r.Schemas[res.Service].Resources[res.Type]
		if res.Data {
			def = r.Schemas[res.Service].DataSources[res.Type]
		}
		for name, f := range def.Outputs {
			typ, err := outputType(f)
			if err != nil {
				return nil, err
			}
			v := cty.UnknownVal(typ)
			if sensitive(f) {
				v = v.Mark("sensitive")
			}
			fields[name] = v
		}
		out[addr] = fields
	}
	return out, nil
}

func (e Engine) readData(ctx context.Context, c config.Config, s Schema, project string, res config.Declaration, def Resource, fields map[string]any, out map[string]cty.Value) (Step, error) {
	p := common(s, project)
	p["address"], p["type"], p["arguments"] = res.Address(), res.Type, fields
	var reply struct {
		Values         map[string]any `json:"values"`
		SensitivePaths []string       `json:"sensitive_paths"`
		Revision       string         `json:"revision"`
	}
	if err := e.call(ctx, c, res.Service, "data.read", p, &reply); err != nil {
		return Step{}, err
	}
	for name, f := range def.Outputs {
		if sensitive(f) {
			continue
		}
		v, ok := reply.Values[name]
		if !ok {
			if f.Required {
				return Step{}, fmt.Errorf("missing data output %s.%s", res.Address(), name)
			}
			continue
		}
		value, err := jsonValue(v)
		if err != nil {
			return Step{}, err
		}
		if _, known, err := decodeField(f, value); err != nil || !known {
			return Step{}, fmt.Errorf("invalid data output %s.%s", res.Address(), name)
		}
		out[name] = value
	}
	for name := range reply.Values {
		if _, ok := def.Outputs[name]; !ok {
			return Step{}, fmt.Errorf("undeclared data output %s.%s", res.Address(), name)
		}
	}
	data, err := json.Marshal(reply)
	if err != nil {
		return Step{}, err
	}
	return Step{Service: res.Service, Address: res.Address(), Change: "read", ReadDigest: fmt.Sprintf("%x", sha256.Sum256(data))}, nil
}
func (e Engine) readOutputs(ctx context.Context, c config.Config, s Schema, project string, res config.Declaration, b binding, out map[string]cty.Value) error {
	for name, f := range s.Resources[res.Type].Outputs {
		if sensitive(f) {
			continue
		}
		p := common(s, project)
		p["resource_key"] = b.Key
		p["revision"] = b.Revision
		p["name"] = name
		var reply struct {
			Value     any    `json:"value"`
			Type      string `json:"type"`
			Sensitive bool   `json:"sensitive"`
		}
		if err := e.call(ctx, c, res.Service, "outputs.read", p, &reply); err != nil {
			return err
		}
		if reply.Sensitive || reply.Type != f.Type {
			return fmt.Errorf("invalid output type: %s.%s", b.Address, name)
		}
		value, err := jsonValue(reply.Value)
		if err != nil {
			return fmt.Errorf("invalid output value")
		}
		if _, known, err := decodeField(f, value); err != nil || !known {
			return fmt.Errorf("invalid output type")
		}
		out[name] = value
	}
	return nil
}
