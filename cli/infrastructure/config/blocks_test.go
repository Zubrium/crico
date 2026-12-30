package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDynamicBlocksAndLimits(t *testing.T) {
	dir := t.TempDir()
	write := func(name, value string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(value), 0600))
	}
	write("crico.yaml", "services: {web: {socket: web.sock}}")
	write("main.hcl", `project "shop" {}
service "web" { schema_version = "1" }
resource "site" "main" {
  service = "web"
  header { name = "first" }
  dynamic "header" {
    for_each = ["second", "third"]
    content { name = header.value }
  }
  origin { host = "example.test" }
}
`)
	c, err := Load(dir)
	require.NoError(t, err)
	specs := map[string]BlockSpec{"header": {MinItems: 1, MaxItems: 3}, "origin": {Single: true, MinItems: 1}}
	values, err := Evaluate(c, c.Resources[0], nil, specs)
	require.NoError(t, err)
	require.Equal(t, 3, values["header"].LengthInt())
	require.Equal(t, "example.test", values["origin"].GetAttr("host").AsString())
	specs["header"] = BlockSpec{MaxItems: 2}
	_, err = Evaluate(c, c.Resources[0], nil, specs)
	require.Error(t, err)
	require.ErrorContains(t, err, "site.main.header")
	require.ErrorContains(t, err, "maximum 2")
}
