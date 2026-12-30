package config

import (
	"fmt"

	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/function"
)

// SecretReference is a source identifier. Its value is never evaluated by HCL.
type SecretReference struct{ Provider, ID string }

func secretFunction() function.Function {
	return function.New(&function.Spec{
		Params: []function.Parameter{{Name: "provider", Type: cty.String}, {Name: "id", Type: cty.String}},
		Type:   function.StaticReturnType(cty.String),
		Impl: func(args []cty.Value, _ cty.Type) (cty.Value, error) {
			ref := SecretReference{Provider: args[0].AsString(), ID: args[1].AsString()}
			if ref.Provider == "" || ref.ID == "" {
				return cty.NilVal, fmt.Errorf("invalid secret reference")
			}
			return cty.StringVal("").Mark(ref), nil
		},
	})
}

func SecretSource(v cty.Value) (SecretReference, bool) {
	var ref SecretReference
	if !v.IsMarked() {
		return ref, false
	}
	raw, marks := v.Unmark()
	if len(marks) != 1 || !raw.RawEquals(cty.StringVal("")) {
		return ref, false
	}
	for mark := range marks {
		var ok bool
		ref, ok = mark.(SecretReference)
		return ref, ok
	}
	return ref, false
}
