package cli_test

import (
	"context"
	"github.com/Zubrium/crico/cli/application"
	"github.com/Zubrium/crico/cli/infrastructure/testservice"
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEngine(t *testing.T) {
	d := testservice.Start(t, "../..")
	e := cli.Engine{Adapters: testAdapters(), Dir: d}
	ctx := context.Background()
	_, err := e.Schema(ctx)
	require.NoError(t, err)
	_, err = e.Manifest(ctx, false)
	require.Error(t, err)
	_, err = e.Manifest(ctx, true)
	require.NoError(t, err)
	_, err = e.Manifest(ctx, false)
	require.NoError(t, err)
	_, err = e.Validate(ctx)
	require.NoError(t, err)
	r, err := e.Plan(ctx)
	require.NoError(t, err)
	require.Equal(t, []cli.Step{{Address: "bucket.assets", Service: "storage", Change: "create"}}, r.Steps)
	m := filepath.Join(d, "crico.manifest.yaml")
	for _, bad := range []string{"format_version: '1'\nproject_id: other", "format_version: '1'\nproject_id: shop\nservices: [{name: storage, service_id: other}]"} {
		require.NoError(t, os.WriteFile(m, []byte(bad), 0600))
		_, err = e.Manifest(ctx, true)
		require.Error(t, err)
		b, _ := os.ReadFile(m)
		require.Equal(t, bad, string(b))
		_, err = e.Plan(ctx)
		require.Error(t, err)
	}
	require.NoError(t, os.Remove(m))
	p := filepath.Join(d, "main.hcl")
	b, err := os.ReadFile(p)
	require.NoError(t, err)
	for _, tc := range [][2]string{{"bucket", "unknown"}, {"name    = \"shop-assets\"", ""}, {"public", "nonsense"}, {"\"1\"", "\"2\""}} {
		require.NoError(t, os.WriteFile(p, []byte(strings.Replace(string(b), tc[0], tc[1], 1)), 0600))
		_, err = e.Plan(ctx)
		require.Error(t, err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = e.Schema(cancelled)
	require.ErrorIs(t, err, context.Canceled)
}
