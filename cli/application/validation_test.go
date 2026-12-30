package cli_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Zubrium/crico/cli/application"
	"github.com/Zubrium/crico/cli/infrastructure/testservice"
	"github.com/stretchr/testify/require"
)

func TestSchemaValidationRejectsInvalidInputs(t *testing.T) {
	dir := testservice.Start(t, "../..")
	e := cli.Engine{Adapters: testAdapters(), Dir: dir}
	ctx := context.Background()
	_, err := e.Manifest(ctx, true)
	require.NoError(t, err)
	for name, body := range map[string]string{
		"unknown type":           `resource "unknown" "x" { service = "storage" }`,
		"missing required":       `resource "bucket" "x" { service = "storage" }`,
		"wrong type":             "resource \"bucket\" \"x\" {\n service = \"storage\"\n name = true\n}",
		"unknown field":          "resource \"bucket\" \"x\" {\n service = \"storage\"\n name = \"x\"\n extra = true\n}",
		"unknown ignore":         "resource \"bucket\" \"x\" {\n service = \"storage\"\n name = \"x\"\n lifecycle { ignore_changes = [\"unknown\"] }\n}",
		"invalid expression":     "resource \"bucket\" \"x\" {\n service = \"storage\"\n name = missing.value\n}",
		"secret in public field": "resource \"bucket\" \"x\" {\n service = \"storage\"\n name = secret(\"env\", \"HOME\")\n}",
		"unknown action":         `action "unknown" "x" { service = "storage" }`,
		"unknown data":           `data "unknown" "x" { service = "storage" }`,
	} {
		t.Run(name, func(t *testing.T) {
			hcl := "project \"shop\" {}\nservice \"storage\" { schema_version = \"1\" }\n" + body + "\n"
			require.NoError(t, os.WriteFile(filepath.Join(dir, "main.hcl"), []byte(hcl), 0600))
			_, err := e.Validate(ctx)
			require.Error(t, err)
			_, err = e.Plan(ctx)
			require.Error(t, err)
		})
	}
}
