package integration

import (
	"context"
	"github.com/Zubrium/crico/sdk/infrastructure"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Zubrium/crico/cli/application"
	"github.com/Zubrium/crico/cli/presentation"
	"github.com/Zubrium/crico/sdk/application"
	"github.com/Zubrium/crico/sdk/domain/schema"
	"github.com/stretchr/testify/require"
)

func TestPreflightDriftAndManualRollback(t *testing.T) {
	ctx := context.Background()
	dir, err := os.MkdirTemp("/tmp", "crico-rollback-")
	require.NoError(t, err)
	t.Cleanup(func() { os.RemoveAll(dir) })
	var registry sdk.Registry
	var writes atomic.Int32
	require.NoError(t, registry.RegisterResource(schema.Resource{Type: "bucket", Fields: schema.Fields{"name": schema.String().Required()}}, sdk.Handlers{
		Plan: func(_ context.Context, r sdk.PlanRequest) (sdk.Change, error) {
			if r.Before == nil {
				return sdk.Create, nil
			}
			return sdk.Noop, nil
		},
		Read: func(_ context.Context, b sdk.Binding) (sdk.ReadResult, error) {
			return sdk.ReadResult{Exists: true, Fields: b.Fields, Revision: b.Revision}, nil
		},
		Preflight: func(context.Context, sdk.PreflightRequest) error { return nil },
		Create: func(_ context.Context, m sdk.Mutation) (sdk.MutationResult, error) {
			writes.Add(1)
			return sdk.MutationResult{Fields: m.Desired, RollbackRef: m.OperationID}, nil
		},
		Delete: func(context.Context, sdk.Mutation) (sdk.MutationResult, error) {
			t.Error("destroy planning must not delete")
			return sdk.MutationResult{}, sdk.ErrDenied
		},
		Rollback: map[sdk.Change]sdk.Compensator{sdk.Create: {
			Plan: func(context.Context, sdk.CompensationRequest) (map[string]any, error) {
				return map[string]any{"effect": "delete"}, nil
			},
			Apply: func(context.Context, sdk.CompensationRequest) (sdk.MutationResult, error) {
				writes.Add(1)
				return sdk.MutationResult{}, nil
			},
		}},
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
resource "bucket" "a" {
  service = "storage"
  name = "a"
}
`), 0600))
	e := cli.Engine{Adapters: presentation.DefaultAdapters(), Dir: dir}
	_, err = e.Manifest(ctx, true)
	require.NoError(t, err)
	p, err := e.Plan(ctx)
	require.NoError(t, err)
	_, err = e.GenerateReference(ctx, "docs/reference")
	require.NoError(t, err)
	for _, file := range []string{"index.md", "schemas.json"} {
		_, err = os.Stat(filepath.Join(dir, "docs/reference", file))
		require.NoError(t, err)
	}
	_, err = e.GenerateReference(ctx, "../outside")
	require.Error(t, err)
	require.NoError(t, os.Symlink(dir, filepath.Join(dir, "linked")))
	_, err = e.GenerateReference(ctx, "linked/reference")
	require.Error(t, err)
	_, err = e.PlanTarget(ctx, []string{"bucket.a"})
	require.NoError(t, err)
	_, err = e.PlanTarget(ctx, []string{"bucket.missing"})
	require.Error(t, err)
	_, err = e.Diff(ctx)
	require.NoError(t, err)
	check, err := e.Preflight(ctx, p)
	require.NoError(t, err)
	require.True(t, check.Complete)
	require.Zero(t, writes.Load())
	run, err := e.Apply(ctx, p, cli.Approvals{Apply: true})
	require.NoError(t, err)
	drift, err := e.Drift(ctx)
	require.NoError(t, err)
	require.True(t, drift.Complete)
	_, err = e.DestroyPlan(ctx)
	require.NoError(t, err)
	undo, err := e.RollbackPlan(ctx, run.RunID)
	require.NoError(t, err)
	require.Equal(t, "rollback", undo.Steps[0].Change)
	require.Equal(t, []string{"storage"}, undo.FullDeletion)
	_, err = e.Apply(ctx, undo, cli.Approvals{Apply: true})
	require.Error(t, err)
	_, err = e.Apply(ctx, undo, cli.Approvals{Apply: true, FullDeletion: []string{"storage"}})
	require.NoError(t, err)
	require.EqualValues(t, 2, writes.Load())
}
