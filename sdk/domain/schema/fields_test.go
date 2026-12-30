package schema

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFieldValidationAndNormalization(t *testing.T) {
	fields := Fields{
		"name":  String().Required().RequiresReplace(),
		"tags":  Map(String()),
		"items": List(Object(Fields{"enabled": Bool().Default(true)})),
		"count": Number().Nullable(),
		"file":  File(),
	}
	r := Resource{Fields: fields}
	value := map[string]any{"name": "web", "tags": map[string]any{"env": "test"},
		"items": []any{map[string]any{}}, "count": nil,
		"file": map[string]any{"sha256": strings.Repeat("a", 64), "size": float64(3)}}
	for _, f := range fields {
		require.NoError(t, f.Check())
	}
	normalized, err := r.Normalize(value)
	require.NoError(t, err)
	require.Equal(t, true, normalized["items"].([]any)[0].(map[string]any)["enabled"])
	require.Nil(t, normalized["count"])
	for _, bad := range []any{
		map[string]any{"sha256": "bad", "size": 1.0},
		map[string]any{"sha256": strings.Repeat("A", 64), "size": 1.0},
		map[string]any{"sha256": strings.Repeat("a", 64), "size": -1.0},
		map[string]any{"sha256": strings.Repeat("a", 64), "size": 1.5},
		map[string]any{"sha256": strings.Repeat("a", 64), "size": "1"},
	} {
		require.Error(t, File().Validate(bad, "file"))
	}
	require.Error(t, List(String()).Validate([]any{true}, "list"))
	require.Error(t, Map(String()).Validate(map[string]any{"x": true}, "map"))
	require.Error(t, Object(Fields{"x": String().Required()}).Validate(map[string]any{}, "object"))
	require.Error(t, (Field{Type: "list"}).Check())
	require.Error(t, (Field{Type: "object"}).Check())
	require.Error(t, (Field{Type: "unknown"}).Check())
	require.True(t, List(String().Sensitive()).ContainsSensitive())
	require.True(t, Object(Fields{"x": String().Sensitive()}).ContainsSensitive())
	require.False(t, String().ContainsSensitive())
}
