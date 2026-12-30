package integration

import (
	"context"
	"github.com/Zubrium/crico/sdk/infrastructure"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Zubrium/crico/cli/application"
	"github.com/Zubrium/crico/cli/presentation"
	"github.com/Zubrium/crico/sdk/application"
	"github.com/Zubrium/crico/sdk/domain/schema"
	"github.com/stretchr/testify/require"
)

func TestIndependentBatchAllowsSuccessfulConsumers(t *testing.T) {
	ctx := context.Background()
	dir, err := os.MkdirTemp("/tmp", "crico-batch-")
	require.NoError(t, err)
	t.Cleanup(func() { os.RemoveAll(dir) })
	var registry sdk.Registry
	var mu sync.Mutex
	written := map[string]bool{}
	var batches atomic.Int32
	require.NoError(t, registry.RegisterResource(schema.Resource{Type: "bucket", Fields: schema.Fields{"name": schema.String().Required()}}, sdk.Handlers{
		Plan: func(context.Context, sdk.PlanRequest) (sdk.Change, error) { return sdk.Create, nil },
		Create: func(_ context.Context, m sdk.Mutation) (sdk.MutationResult, error) {
			mu.Lock()
			defer mu.Unlock()
			written[m.Address] = true
			return sdk.MutationResult{Fields: m.Desired}, nil
		},
	}))
	server, err := newSDKServer(sdk.Config{ServiceID: "storage", SchemaVersion: "1", Registry: &registry, Access: access{},
		Store: &infrastructure.MemoryStore{}, StatusTTL: time.Hour, KeyTTL: time.Hour,
		BatchGroup: &sdk.BatchGroup{MaxSize: 10, Types: []string{"bucket"}, Apply: func(_ context.Context, items []sdk.GroupMutation) map[string]sdk.BatchResult {
			batches.Add(1)
			mu.Lock()
			defer mu.Unlock()
			out := map[string]sdk.BatchResult{}
			for _, m := range items {
				if m.Address == "bucket.b" {
					out[m.StepID] = sdk.BatchResult{Err: sdk.ErrConflict}
					continue
				}
				written[m.Address] = true
				out[m.StepID] = sdk.BatchResult{Result: sdk.MutationResult{Fields: m.Desired}}
			}
			return out
		}}})
	require.NoError(t, err)
	l, err := net.Listen("unix", filepath.Join(dir, "service.sock"))
	require.NoError(t, err)
	go server.Serve(l)
	t.Cleanup(func() { require.NoError(t, server.Stop(ctx)) })
	require.NoError(t, os.WriteFile(filepath.Join(dir, "crico.yaml"), []byte("services: {storage: {socket: service.sock}}\n"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.hcl"), []byte(`project "shop" {}
service "storage" { schema_version = "1" }
resource "bucket" "a" {
  service = "storage"
  name = "a"
}
resource "bucket" "b" {
  service = "storage"
  name = "b"
}
resource "bucket" "c" {
  service = "storage"
  name = "c"
  depends_on = [resource.bucket.a]
}
resource "bucket" "d" {
  service = "storage"
  name = "d"
  depends_on = [resource.bucket.b]
}
`), 0600))
	e := cli.Engine{Adapters: presentation.DefaultAdapters(), Dir: dir}
	_, err = e.Manifest(ctx, true)
	require.NoError(t, err)
	p, err := e.Plan(ctx)
	require.NoError(t, err)
	require.Len(t, p.Groups, 1)
	require.Equal(t, "independent", p.Groups[0].Mode)
	run, err := e.Apply(ctx, p, cli.Approvals{Apply: true})
	require.Error(t, err)
	states := map[string]string{}
	for i, step := range p.Steps {
		states[step.Address] = run.States[i]
	}
	require.Equal(t, map[string]string{"bucket.a": "succeeded", "bucket.b": "failed", "bucket.c": "succeeded", "bucket.d": "blocked"}, states)
	require.EqualValues(t, 1, batches.Load())
	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, map[string]bool{"bucket.a": true, "bucket.c": true}, written)
}
