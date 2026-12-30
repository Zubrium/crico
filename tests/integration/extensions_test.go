package integration

import (
	"context"
	"github.com/Zubrium/crico/sdk/infrastructure"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Zubrium/crico/cli/application"
	"github.com/Zubrium/crico/cli/presentation"
	"github.com/Zubrium/crico/sdk/application"
	"github.com/Zubrium/crico/sdk/domain/schema"
	"github.com/stretchr/testify/require"
)

func TestProductFunctionDataAndAction(t *testing.T) {
	ctx := context.Background()
	dir, err := os.MkdirTemp("/tmp", "crico-extensions-")
	require.NoError(t, err)
	t.Cleanup(func() { os.RemoveAll(dir) })
	var registry sdk.Registry
	var actions atomic.Int32
	require.NoError(t, registry.RegisterFunction(schema.Function{Name: "upper",
		Parameters: []schema.Parameter{{Name: "value", Field: schema.String().Required()}}, Result: schema.String()},
		func(_ context.Context, args []any) (any, error) { return strings.ToUpper(args[0].(string)), nil }))
	require.NoError(t, registry.RegisterData(schema.DataSource{Type: "region",
		Fields: schema.Fields{"name": schema.String().Required()}, Outputs: schema.Fields{"id": schema.String().Required()}},
		func(_ context.Context, r sdk.DataRequest) (sdk.DataResult, error) {
			return sdk.DataResult{Values: map[string]any{"id": r.Arguments["name"]}, Revision: "1"}, nil
		}))
	require.NoError(t, registry.RegisterAction(schema.Action{Type: "restart", Fields: schema.Fields{"name": schema.String().Required()}},
		func(_ context.Context, r sdk.ActionRequest) error {
			if r.Inputs["name"] == "WEST" {
				actions.Add(1)
			}
			return nil
		}))
	server, err := newSDKServer(sdk.Config{ServiceID: "storage", SchemaVersion: "1", Registry: &registry,
		Access: access{}, Store: &infrastructure.MemoryStore{}, StatusTTL: time.Hour, KeyTTL: time.Hour})
	require.NoError(t, err)
	l, err := net.Listen("unix", filepath.Join(dir, "service.sock"))
	require.NoError(t, err)
	go server.Serve(l)
	t.Cleanup(func() { require.NoError(t, server.Stop(ctx)) })
	require.NoError(t, os.WriteFile(filepath.Join(dir, "crico.yaml"), []byte("services: {storage: {socket: service.sock}}\n"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.hcl"), []byte(`project "shop" {}
service "storage" { schema_version = "1" }
data "region" "west" {
  service = "storage"
  name = "west"
}
action "restart" "web" {
  service = "storage"
  name = storage::upper(data.region.west.id)
}
`), 0600))
	e := cli.Engine{Adapters: presentation.DefaultAdapters(), Dir: dir}
	_, err = e.Manifest(ctx, true)
	require.NoError(t, err)
	p, err := e.Plan(ctx)
	require.NoError(t, err)
	require.Len(t, p.Steps, 2)
	run, err := e.Apply(ctx, p, cli.Approvals{Apply: true})
	require.NoError(t, err)
	require.Equal(t, []string{"succeeded", "succeeded"}, run.States)
	require.EqualValues(t, 1, actions.Load())
}
