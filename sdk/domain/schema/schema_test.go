package schema

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestValidate(t *testing.T) {
	r := Resource{Type: "bucket", Fields: Fields{"name": String().Required(), "public": Bool()}}
	require.NoError(t, r.Validate(map[string]any{"name": "test"}))
	require.NoError(t, r.Validate(map[string]any{"name": "test", "public": true}))
	for _, tc := range []map[string]any{nil, {"name": false}, {"name": "x", "public": "yes"}, {"unexpected": true}} {
		require.Error(t, r.Validate(tc))
	}
}

func TestNestedDefaultsAndNull(t *testing.T) {
	r := Resource{Type: "site", Fields: Fields{
		"port":        Number().Default(443),
		"description": String().Nullable(),
		"headers":     List(Object(Fields{"name": String().Required(), "value": String().Default("default")})).Required(),
	}}
	v, err := r.Normalize(map[string]any{"description": nil, "headers": []any{map[string]any{"name": "X-Site"}}})
	require.NoError(t, err)
	require.Equal(t, 443, v["port"])
	require.Nil(t, v["description"])
	require.Equal(t, "default", v["headers"].([]any)[0].(map[string]any)["value"])
	require.Error(t, r.Validate(map[string]any{"headers": []any{map[string]any{"name": false}}}))
	require.Error(t, String().Default(false).Check())
}

func TestBlockExpansionAndValidation(t *testing.T) {
	r, err := (Resource{Type: "site", Fields: Fields{}, Blocks: map[string]Block{
		"header": {Fields: Fields{"name": String().Required()}, MinItems: 1, MaxItems: 2},
		"origin": {Fields: Fields{"host": String().Required()}, Single: true, MinItems: 1},
	}}).ExpandBlocks()
	require.NoError(t, err)
	good := map[string]any{"header": []any{map[string]any{"name": "x"}}, "origin": map[string]any{"host": "h"}}
	require.NoError(t, r.Validate(good))
	good["header"] = []any{map[string]any{"name": "x"}, map[string]any{"name": "y"}, map[string]any{"name": "z"}}
	require.Error(t, r.Validate(good))
	_, err = (Resource{Fields: Fields{"header": String()}, Blocks: map[string]Block{"header": {Fields: Fields{}}}}).ExpandBlocks()
	require.Error(t, err)
}
