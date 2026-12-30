package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCycleReportsAddressesAndSourceLocations(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "crico.yaml"), []byte("services: {s: {socket: s.sock}}"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.hcl"), []byte(`project "shop" {}
service "s" { schema_version = "1" }
resource "bucket" "a" {
  service = "s"
  name = resource.bucket.b.outputs.name
}
resource "bucket" "b" {
  service = "s"
  depends_on = [resource.bucket.a]
}
`), 0600))
	c, err := Load(dir)
	require.NoError(t, err)
	_, err = OrderedResources(c.Resources)
	require.Error(t, err)
	require.Contains(t, err.Error(), "bucket.a")
	require.Contains(t, err.Error(), "bucket.b")
	require.Contains(t, err.Error(), "main.hcl:5")
	require.Contains(t, err.Error(), "main.hcl:9")
}
