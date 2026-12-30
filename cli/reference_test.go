package cli

import (
	"html"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReferenceDescribesNestedFieldsWithoutSecrets(t *testing.T) {
	var out strings.Builder
	f := Field{Type: "object", Description: "Settings", Fields: map[string]Field{
		"password": {Type: "string", Sensitive: true, HasDefault: true, Default: "private"},
		"size":     {Type: "number", HasDefault: true, Default: 2},
		"tags":     {Type: "list", Element: &Field{Type: "string", Required: true}},
	}}
	writeFieldReference(&out, "config", f, "", html.EscapeString)
	require.Contains(t, out.String(), "Settings")
	require.Contains(t, out.String(), "secret")
	require.Contains(t, out.String(), "по умолчанию")
	require.Contains(t, out.String(), "элемент")
	require.NotContains(t, out.String(), "private")
}
