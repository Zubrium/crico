package coreconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	d "github.com/Zubrium/crico/cli/domain/coreconfig"
)

func TestDotenvIsData(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	marker := filepath.Join(dir, "not-created")
	if e := os.WriteFile(path, []byte("TOKEN='$(touch "+marker+")'\nPLAIN=value # comment\n"), 0600); e != nil {
		t.Fatal(e)
	}
	env, e := Environment(path, false)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.HasPrefix(env["TOKEN"], "$(touch ") || env["PLAIN"] != "value" {
		t.Fatal("dotenv value changed")
	}
	if _, e = os.Stat(marker); !os.IsNotExist(e) {
		t.Fatal("dotenv executed")
	}
}
func TestHCLReferencesBlocksAndRedaction(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "main.hcl")
	src := `resource "button" "base" {
  intent = "manage"
  label = secret("LABEL")
}
resource "page" "home" {
  intent = "manage"
  title = resource.button.base.id
  section {
    values = [resource.button.base.id, "literal"]
    inner {
      title = "nested"
    }
  }
}
`
	if e := os.WriteFile(path, []byte(src), 0600); e != nil {
		t.Fatal(e)
	}
	desc := d.Description{Resources: map[string]d.Descriptor{
		"button": {Fields: map[string]d.Field{"label": {Type: "string"}}},
		"page": {Fields: map[string]d.Field{"title": {Type: "string"}, "section": {Type: "object", Block: true, Fields: map[string]d.Field{
			"values": {Type: "list"}, "inner": {Type: "object", Block: true, Fields: map[string]d.Field{"title": {Type: "string"}}},
		}}}},
	}}
	result, e := Load(path, desc, map[string]string{"LABEL": "private"})
	if e != nil {
		t.Fatal(e)
	}
	if len(result.Resources) != 2 || len(result.Resources[1].Dependencies) != 1 || result.Resources[1].Dependencies[0] != "button.base" {
		t.Fatal("reference graph missing")
	}
	if result.Location("page.home", "title") == "" {
		t.Fatal("source location missing")
	}
	if _, e = Load(path, desc, map[string]string{}); e == nil || strings.Contains(e.Error(), "private") {
		t.Fatal("missing secret not rejected safely")
	}
}

func FuzzHCL(f *testing.F) {
	f.Add(`resource "thing" "one" {
 intent = "manage"
 name = "example"
}`)
	f.Add("invalid {")
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 1<<16 {
			t.Skip()
		}
		_, _ = parseHCL("main.hcl", []byte(input), d.Description{Resources: map[string]d.Descriptor{"thing": {Fields: map[string]d.Field{"name": {Type: "string"}}}}}, map[string]string{})
	})
}
