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

func TestAtomicGroup(t *testing.T) {
	ctx := context.Background()
	dir, err := os.MkdirTemp("/tmp", "crico-group-")
	require.NoError(t, err)
	t.Cleanup(func() { os.RemoveAll(dir) })
	var registry sdk.Registry
	var singles, groups atomic.Int32
	var fail atomic.Bool
	fail.Store(true)
	var mu sync.Mutex
	objects := map[string]bool{}
	require.NoError(t, registry.RegisterResource(schema.Resource{Type: "bucket", Fields: schema.Fields{"name": schema.String().Required()}}, sdk.Handlers{
		Plan: func(context.Context, sdk.PlanRequest) (sdk.Change, error) { return sdk.Create, nil },
		Create: func(_ context.Context, m sdk.Mutation) (sdk.MutationResult, error) {
			singles.Add(1)
			return sdk.MutationResult{Fields: m.Desired}, nil
		},
	}))
	server, err := newSDKServer(sdk.Config{ServiceID: "storage", SchemaVersion: "1", Registry: &registry, Access: access{},
		Store: &infrastructure.MemoryStore{}, StatusTTL: time.Hour, KeyTTL: time.Hour, LockScope: "project",
		AtomicGroup: &sdk.AtomicGroup{MaxSize: 10, Types: []string{"bucket"}, Apply: func(_ context.Context, items []sdk.GroupMutation) (map[string]sdk.MutationResult, error) {
			groups.Add(1)
			if fail.Load() {
				return nil, sdk.ErrConflict
			}
			mu.Lock()
			defer mu.Unlock()
			result := map[string]sdk.MutationResult{}
			for _, m := range items {
				if objects[m.Address] {
					return nil, sdk.ErrConflict
				}
			}
			for _, m := range items {
				objects[m.Address] = true
				result[m.StepID] = sdk.MutationResult{Fields: m.Desired}
			}
			return result, nil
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
`), 0600))
	e := cli.Engine{Adapters: presentation.DefaultAdapters(), Dir: dir}
	_, err = e.Manifest(ctx, true)
	require.NoError(t, err)
	p, err := e.Plan(ctx)
	require.NoError(t, err)
	require.Len(t, p.Groups, 1)
	require.Equal(t, "atomic", p.Groups[0].Mode)
	_, err = e.Apply(ctx, p, cli.Approvals{Apply: true})
	require.Error(t, err)
	require.Empty(t, objects)
	require.Zero(t, singles.Load())
	fail.Store(false)
	run, err := e.Apply(ctx, p, cli.Approvals{Apply: true})
	require.NoError(t, err)
	require.Equal(t, []string{"succeeded", "succeeded"}, run.States)
	require.Len(t, objects, 2)
	require.EqualValues(t, 2, groups.Load())
	require.Zero(t, singles.Load())
}
