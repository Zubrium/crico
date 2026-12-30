package config

import (
	"fmt"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/function"
)

type FileSource struct{ Path string }

func fileFunction() function.Function {
	return function.New(&function.Spec{
		Params: []function.Parameter{{Name: "path", Type: cty.String}},
		Type:   function.StaticReturnType(cty.String),
		Impl: func(args []cty.Value, _ cty.Type) (cty.Value, error) {
			path := args[0].AsString()
			if path == "" {
				return cty.NilVal, fmt.Errorf("empty file path")
			}
			return cty.StringVal("").Mark(FileSource{Path: path}), nil
		},
	})
}
func FileReference(v cty.Value) (FileSource, bool) {
	var ref FileSource
	if !v.IsMarked() {
		return ref, false
	}
	raw, marks := v.Unmark()
	if len(marks) != 1 || !raw.RawEquals(cty.StringVal("")) {
		return ref, false
	}
	for mark := range marks {
		var ok bool
		ref, ok = mark.(FileSource)
		return ref, ok
	}
	return ref, false
}
