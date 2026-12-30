package config

import (
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	d := t.TempDir()
	write := func(name, value string) {
		require.NoError(t, os.WriteFile(filepath.Join(d, name), []byte(value), 0600))
	}
	_, err := Load(d)
	require.Error(t, err)
	write("crico.yaml", "services: {storage: {socket: demo.sock}}")
	_, err = Load(d)
	require.Error(t, err)
	h, err := os.ReadFile("../../../examples/basic/main.hcl")
	require.NoError(t, err)
	write("main.hcl", string(h))
	write("ignored.txt", "")
	c, err := Load(d)
	require.NoError(t, err)
	require.Equal(t, "shop", c.Project)
	for _, bad := range []string{"bad", `project "dup" {}`, `service "storage" {schema_version="1"}`, `resource "bucket" "x" {service="unknown"}`, `resource "bucket" "assets" {service="storage"}`} {
		write("more.hcl", bad)
		_, err = Load(d)
		require.Error(t, err)
	}
	write("crico.yaml", "services: {}\n---\nservices: {}")
	_, err = Load(d)
	require.Error(t, err)
}
func FuzzLoad(f *testing.F) {
	f.Add("project \"x\" {}", "services: {}")
	f.Fuzz(func(t *testing.T, h, y string) {
		d := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(d, "main.hcl"), []byte(h), 0600))
		require.NoError(t, os.WriteFile(filepath.Join(d, "crico.yaml"), []byte(y), 0600))
		_, _ = Load(d)
	})
}
