package cli

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zclconf/go-cty/cty"
)

func TestFieldConversions(t *testing.T) {
	str := Field{Type: "string"}
	num := Field{Type: "number"}
	obj := Field{Type: "object", Fields: map[string]Field{"name": str}}
	for _, tc := range []struct {
		field Field
		value any
		good  bool
	}{
		{str, "x", true}, {str, 42, false}, {Field{Type: "string", Nullable: true}, nil, true}, {str, nil, false},
		{Field{Type: "bool"}, true, true}, {Field{Type: "bool"}, "true", false},
		{num, 3.0, true}, {num, 3.5, true}, {num, "3", false},
		{Field{Type: "list", Element: &str}, []any{"a", "b"}, true},
		{Field{Type: "list", Element: &str}, []any{true}, false},
		{Field{Type: "map", Element: &num}, map[string]any{"a": 1.0}, true},
		{Field{Type: "map", Element: &num}, map[string]any{"a": false}, false},
		{obj, map[string]any{"name": "a"}, true}, {obj, map[string]any{"other": true}, false},
	} {
		_, err := normalizeValue(tc.field, tc.value)
		if tc.good {
			require.NoError(t, err)
		} else {
			require.Error(t, err)
		}
	}
	for _, f := range []Field{str, num, {Type: "bool"}, {Type: "list", Element: &str}, {Type: "map", Element: &num}, obj, {Type: "file"}} {
		typ, err := fieldType(f)
		require.NoError(t, err)
		require.True(t, compatible(f, typ))
		require.True(t, compatible(f, cty.DynamicPseudoType))
	}
	_, err := fieldType(Field{Type: "list"})
	require.Error(t, err)
	_, err = fieldType(Field{Type: "invalid"})
	require.Error(t, err)
	require.True(t, sensitive(Field{Type: "list", Element: &Field{Type: "string", Sensitive: true}}))
	require.True(t, sensitive(Field{Type: "object", Fields: map[string]Field{"x": {Sensitive: true}}}))
	require.False(t, sensitive(obj))
	_, known, err := decodeField(str, cty.UnknownVal(cty.String))
	require.NoError(t, err)
	require.False(t, known)
	_, known, err = decodeField(Field{Type: "string", Nullable: true}, cty.NullVal(cty.String))
	require.NoError(t, err)
	require.True(t, known)
	_, _, err = decodeField(str, cty.StringVal("secret").Mark("sensitive"))
	require.Error(t, err)
	_, err = normalizeFields(map[string]Field{"x": str}, map[string]any{"x": "a", "unknown": true})
	require.Error(t, err)
}
