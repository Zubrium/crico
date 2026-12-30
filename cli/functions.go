package cli

import (
	"context"
	"fmt"

	"github.com/Zubrium/crico/cli/internal/config"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"
	"github.com/zclconf/go-cty/cty/function"
)

type Parameter struct {
	Name  string `json:"name"`
	Field Field  `json:"field"`
}
type Function struct {
	Name       string      `json:"name"`
	Parameters []Parameter `json:"parameters"`
	Result     Field       `json:"result"`
}

func (e Engine) bindFunctions(ctx context.Context, c *config.Config, r Report) error {
	c.Functions = map[string]function.Function{}
	for service, schema := range r.Schemas {
		for name, def := range schema.Functions {
			service, name, def, schema := service, name, def, schema
			if name != def.Name {
				return fmt.Errorf("invalid function schema")
			}
			resultType, err := fieldType(def.Result)
			if err != nil {
				return err
			}
			params := make([]function.Parameter, len(def.Parameters))
			for i, p := range def.Parameters {
				typ, err := fieldType(p.Field)
				if err != nil || sensitive(p.Field) {
					return fmt.Errorf("invalid function parameter")
				}
				params[i] = function.Parameter{Name: p.Name, Type: typ, AllowMarked: true}
			}
			f := function.New(&function.Spec{Params: params, Type: function.StaticReturnType(resultType), Impl: func(args []cty.Value, _ cty.Type) (cty.Value, error) {
				values := make([]any, len(args))
				for i, v := range args {
					raw, known, err := decodeField(def.Parameters[i].Field, v)
					if err != nil || !known {
						return cty.NilVal, fmt.Errorf("invalid function argument")
					}
					values[i] = raw
				}
				p := common(schema, r.Project)
				p["name"] = name
				p["args"] = values
				var reply struct {
					Value any    `json:"value"`
					Type  string `json:"type"`
				}
				if err := e.call(ctx, *c, service, "functions.call", p, &reply); err != nil {
					return cty.NilVal, err
				}
				if reply.Type != def.Result.Type {
					return cty.NilVal, fmt.Errorf("invalid function result type")
				}
				v, err := jsonValue(reply.Value)
				if err != nil {
					return cty.NilVal, err
				}
				if _, known, err := decodeField(def.Result, v); err != nil || !known {
					return cty.NilVal, fmt.Errorf("invalid function result")
				}
				return convert.Convert(v, resultType)
			}})
			c.Functions[service+"::"+name] = f
		}
	}
	return nil
}
