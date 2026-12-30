package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/function"
)

func TestDirectoryOrderAndTypedDeferredCall(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0600))
	}
	write("crico.yaml", "services: {}")
	write("middle.hcl", `project "p" {}
service "s" {
  schema_version = "1"
  timeout = "2s"
}
service "other" { schema_version = "1" }
`)
	write("consumer.hcl", `resource "bucket" "out" {
 service = "s"
 name = other::normalize(data.region.lookup.id)
}
data "region" "lookup" {
 service = "other"
 name = resource.bucket.input.outputs.url
}
`)
	write("z.hcl", `resource "bucket" "input" { service = "s" }`)
	for i := 0; i < 2; i++ {
		if i == 1 {
			require.NoError(t, os.Rename(filepath.Join(dir, "z.hcl"), filepath.Join(dir, "a.hcl")))
		}
		c, err := Load(dir)
		require.NoError(t, err)
		require.Equal(t, "2s", c.Services["s"].Connection.Timeout)
		ordered, err := OrderedResources(c.Resources)
		require.NoError(t, err)
		require.Len(t, ordered, 3)
		require.Equal(t, "bucket.input", ordered[0].Address())
		require.Equal(t, "data.region.lookup", ordered[1].Address())
		require.Equal(t, "bucket.out", ordered[2].Address())
		calls := []string{}
		c.Functions = map[string]function.Function{}
		for _, name := range []string{"s", "other"} {
			c.Functions[name+"::normalize"] = function.New(&function.Spec{Params: []function.Parameter{{Name: "input", Type: cty.String}}, Type: function.StaticReturnType(cty.String), Impl: func(args []cty.Value, _ cty.Type) (cty.Value, error) {
				calls = append(calls, name)
				return args[0], nil
			}})
		}
		outputs := map[string]map[string]cty.Value{"data.region.lookup": {"id": cty.UnknownVal(cty.String)}}
		fields, err := Evaluate(c, ordered[2], outputs)
		require.NoError(t, err)
		require.Equal(t, cty.String, fields["name"].Type())
		require.False(t, fields["name"].IsKnown())
		require.Empty(t, calls)
		outputs["data.region.lookup"]["id"] = cty.StringVal("east")
		fields, err = Evaluate(c, ordered[2], outputs)
		require.NoError(t, err)
		require.Equal(t, "east", fields["name"].AsString())
		require.Equal(t, []string{"other"}, calls)
	}
}

func TestRejectAmbiguousDeclarations(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"duplicate lifecycle", `resource "bucket" "x" {
 service = "s"
 lifecycle { prevent_destroy = true }
 lifecycle { prevent_destroy = false }
}`},
		{"undeclared service in empty collection", `resource "bucket" "x" {
 service = "typo"
 count = 0
}`},
		{"data move", `resource "bucket" "x" { service = "s" }
moved {
 from = data.region.a
 to = resource.bucket.x
}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(d, "crico.yaml"), []byte("services: {}"), 0600))
			require.NoError(t, os.WriteFile(filepath.Join(d, "main.hcl"), []byte("project \"p\" {}\nservice \"s\" { schema_version = \"1\" }\n"+tc.body), 0600))
			_, err := Load(d)
			require.Error(t, err)
		})
	}
}
