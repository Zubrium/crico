package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zclconf/go-cty/cty"
)

func TestLocalModulesAndDependencies(t *testing.T) {
	dir := t.TempDir()
	put := func(path, content string) {
		t.Helper()
		p := filepath.Join(dir, path)
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0700))
		require.NoError(t, os.WriteFile(p, []byte(content), 0600))
	}
	put("crico.yaml", "services: {storage: {socket: unused.sock}}\nmodule_dirs: [./modules/outer, ./modules/inner]\n")
	put("main.hcl", `project "shop" {}
service "storage" { schema_version = "1" }
resource "bucket" "origin" { service = "storage" }
module "first" {
  source = "./modules/outer"
  prefix = resource.bucket.origin.outputs.url
}
module "second" {
  source = "./modules/outer"
  prefix = "other"
}
resource "bucket" "consumer" {
  service = "storage"
  name = module.first.url
}
`)
	put("modules/outer/main.hcl", `variable "prefix" {}
locals { name = upper(var.prefix) }
module "nested" {
  source = "../inner"
  name = local.name
}
output "url" { value = module.nested.url }
`)
	put("modules/inner/main.hcl", `variable "name" {}
resource "bucket" "item" {
  service = "storage"
  name = var.name
}
output "url" { value = resource.bucket.item.outputs.url }
`)
	c, err := Load(dir)
	require.NoError(t, err)
	require.Len(t, c.Resources, 4)
	ordered, err := OrderedResources(c.Resources)
	require.NoError(t, err)
	var consumer Resource
	var first, second string
	for _, r := range ordered {
		if r.Address() == "bucket.consumer" {
			consumer = r
		}
		if r.Name == (moduleScope{"first", "nested"}).name("r", "item") {
			first = r.Address()
		}
		if r.Name == (moduleScope{"second", "nested"}).name("r", "item") {
			second = r.Address()
		}
	}
	require.NotEmpty(t, first)
	require.NotEmpty(t, second)
	require.Contains(t, consumer.Dependencies, first)
	outputs := map[string]map[string]cty.Value{
		"bucket.origin": {"url": cty.StringVal("origin")},
		first:           {"url": cty.StringVal("first-url")},
		second:          {"url": cty.StringVal("second-url")},
	}
	fields, err := c.EvalResource(consumer, outputs)
	require.NoError(t, err)
	require.Equal(t, "first-url", fields["name"].AsString())
}

func TestModuleSourcesFailClosed(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "module"), 0700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "crico.yaml"), []byte("services: {}\nmodule_dirs: [./module]\n"), 0600))
	for _, source := range []string{"https://example.test/module", "git::https://example.test/repo", "./unlisted", "./module"} {
		t.Run(source, func(t *testing.T) {
			root := "project \"shop\" {}\nmodule \"x\" { source = \"" + source + "\" }\n"
			require.NoError(t, os.WriteFile(filepath.Join(dir, "main.hcl"), []byte(root), 0600))
			require.NoError(t, os.WriteFile(filepath.Join(dir, "module", "main.hcl"), []byte("module \"cycle\" { source = \"./\" }"), 0600))
			_, err := Load(dir)
			require.Error(t, err)
		})
	}
}
