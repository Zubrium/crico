package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zclconf/go-cty/cty"
)

func TestInstanceExpansion(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0600))
	}
	write("crico.yaml", "services: {storage: {socket: demo.sock}}")
	write("main.hcl", `project "shop" {}
service "storage" { schema_version = "1" }
variable "names" { default = { west = "W", east = "E" } }
locals { size = 2 }
resource "bucket" "regional" {
 service = "storage"
 for_each = var.names
 name = each.value
}
resource "bucket" "numbered" {
 service = "storage"
 count = local.size
 name = tostring(count.index)
}
resource "bucket" "consumer" {
 service = "storage"
 name = resource.bucket.regional["east"].outputs.url
}
`)
	c, err := Load(dir)
	require.NoError(t, err)
	require.Len(t, c.Resources, 5)
	by := map[string]Resource{}
	for _, r := range c.Resources {
		by[r.Address()] = r
	}
	require.Contains(t, by, `bucket.regional["east"]`)
	require.Contains(t, by, "bucket.numbered[0]")
	require.Equal(t, []string{`bucket.regional["east"]`}, by["bucket.consumer"].Dependencies)
	outputs := map[string]map[string]cty.Value{`bucket.regional["east"]`: {"url": cty.StringVal("url")}}
	v, err := Evaluate(c, by["bucket.consumer"], outputs)
	require.NoError(t, err)
	require.Equal(t, "url", v["name"].AsString())
	v, err = Evaluate(c, by[`bucket.regional["west"]`], outputs)
	require.NoError(t, err)
	require.Equal(t, "W", v["name"].AsString())
}
func TestUnknownCountRejected(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "crico.yaml"), []byte("services: {s: {socket: s}}"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.hcl"), []byte(`project "p" {}
service "s" {schema_version = "1"}
resource "bucket" "x" {
 service = "s"
 count = resource.bucket.other.outputs.count
}
`), 0600))
	_, err := Load(dir)
	require.Error(t, err)
	require.ErrorContains(t, err, "count")
	require.ErrorContains(t, err, "main.hcl:5")
}
