package config

import (
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/stretchr/testify/require"
	"github.com/zclconf/go-cty/cty"
)

func TestHCLDeclarationsAndValidation(t *testing.T) {
	t.Setenv("CRICO_VAR_size", "4")
	newConfig := func() Config {
		return Config{Services: map[string]Service{}, Variables: map[string]cty.Value{}, Locals: map[string]hcl.Expression{}}
	}
	c := newConfig()
	src := `project "shop" {}
service "storage" {
  schema_version = "1"
  socket = "demo.sock"
}
variable "size" { default = 2 }
locals { label = "assets" }
resource "bucket" "new" {
  service = "storage"
  lifecycle {
    prevent_destroy = true
    create_before_destroy = true
    ignore_changes = ["name"]
  }
}
action "restart" "web" { service = "storage" }
data "region" "west" { service = "storage" }
moved {
  from = resource.bucket.old
  to = resource.bucket.new
}
policy "safe" {
  prevent_destroy = true
  require_approval = true
  max_deletions = 2
}
`
	require.NoError(t, parseSource("main.hcl", []byte(src), &c, map[string]bool{}))
	require.Equal(t, "shop", c.Project)
	size, _ := c.Variables["size"].AsBigFloat().Int64()
	require.Equal(t, int64(4), size)
	require.Len(t, c.Resources, 3)
	require.True(t, c.Resources[0].Lifecycle.CreateBeforeDestroy)
	require.Equal(t, "bucket.old", c.Moves[0].From)
	require.Equal(t, 2, *c.Policies[0].MaxDeletions)
	for _, invalid := range []string{
		`x = 1`, `project {}`, `service "x" {}`,
		"service \"x\" {\n schema_version = \"1\"\n unknown = \"x\"\n}",
		`variable "x" {}`, `locals "bad" {}`,
		"moved {\n from = resource.bucket.x\n to = resource.bucket.x\n}",
		"policy \"x\" { max_deletions = -1 }",
		"policy \"x\" { unknown = true }",
		"resource \"bucket\" \"x\" {\n service = \"storage\"\n lifecycle { unknown = true }\n}",
		"action \"x\" \"y\" {\n service = \"storage\"\n invalid {}\n}",
	} {
		c := newConfig()
		require.Error(t, parseSource("invalid.hcl", []byte(invalid), &c, map[string]bool{}), invalid)
	}
}
