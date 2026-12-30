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

func TestResourceLifecycleAndProtection(t *testing.T) {
	ctx := context.Background()
	dir, err := os.MkdirTemp("/tmp", "crico-lifecycle-")
	require.NoError(t, err)
	t.Cleanup(func() { os.RemoveAll(dir) })
	var registry sdk.Registry
	var writes atomic.Int32
	write := func(_ context.Context, m sdk.Mutation) (sdk.MutationResult, error) {
		if writes.Add(1) == 1 {
			return sdk.MutationResult{}, sdk.ErrUnknown
		}
		return sdk.MutationResult{Fields: m.Desired}, nil
	}
	require.NoError(t, registry.RegisterResource(schema.Resource{Type: "bucket", Fields: schema.Fields{
		"name": schema.String().Required().RequiresReplace(), "label": schema.String().Required(),
	}}, sdk.Handlers{
		Plan: func(_ context.Context, r sdk.PlanRequest) (sdk.Change, error) {
			if r.Before == nil {
				return sdk.Create, nil
			}
			return sdk.Update, nil
		},
		Read: func(_ context.Context, b sdk.Binding) (sdk.ReadResult, error) {
			return sdk.ReadResult{Exists: true, Fields: b.Fields, Revision: b.Revision}, nil
		},
		Create: write, Update: write, Delete: write, ReplacementOrder: "create_before_delete",
		Replace: func(_ context.Context, m sdk.Mutation) (sdk.MutationResult, error) {
			writes.Add(1)
			return sdk.MutationResult{Fields: m.Desired, Phases: []sdk.Phase{
				{ID: m.OperationID + "-create", Change: sdk.Create, State: "succeeded"},
				{ID: m.OperationID + "-delete", Change: sdk.Delete, State: "succeeded"},
			}}, nil
		},
	}))
	server, err := newSDKServer(sdk.Config{ServiceID: "storage", SchemaVersion: "1", Registry: &registry,
		Reconciler: func(_ context.Context, _ sdk.Operation, p sdk.Pending) (sdk.Reconciliation, error) {
			return sdk.Reconciliation{State: "succeeded", Result: sdk.MutationResult{Fields: p.Inputs}}, nil
		},
		Access: access{}, Store: &infrastructure.MemoryStore{}, StatusTTL: time.Hour, KeyTTL: time.Hour})
	require.NoError(t, err)
	l, err := net.Listen("unix", filepath.Join(dir, "service.sock"))
	require.NoError(t, err)
	go server.Serve(l)
	t.Cleanup(func() { require.NoError(t, server.Stop(ctx)) })
	require.NoError(t, os.WriteFile(filepath.Join(dir, "crico.yaml"), []byte("services: {storage: {socket: service.sock}}\n"), 0600))
	writeHCL := func(body string) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "main.hcl"), []byte("project \"shop\" {}\nservice \"storage\" { schema_version = \"1\" }\n"+body), 0600))
	}
	resource := func(address, name, label, lifecycle string) string {
		return "resource \"bucket\" \"" + address + "\" {\n service = \"storage\"\n name = \"" + name + "\"\n label = \"" + label + "\"\n " + lifecycle + "\n}\n"
	}
	e := cli.Engine{Adapters: presentation.DefaultAdapters(), Dir: dir}
	writeHCL(resource("a", "first", "one", ""))
	_, err = e.Manifest(ctx, true)
	require.NoError(t, err)
	apply := func(change string, approvals cli.Approvals) {
		t.Helper()
		p, err := e.Plan(ctx)
		require.NoError(t, err)
		require.Len(t, p.Steps, 1)
		require.Equal(t, change, p.Steps[0].Change)
		run, err := e.Apply(ctx, p, approvals)
		if change != "create" {
			require.NoError(t, err)
			return
		}
		require.Error(t, err)
		require.Equal(t, "unknown", run.Steps[0].State)
		_, err = e.Resume(ctx, run.RunID, approvals)
		require.Error(t, err)
		require.EqualValues(t, 1, writes.Load())
		op, err := server.Reconcile(ctx, run.Steps[0].OperationID)
		require.NoError(t, err)
		require.Equal(t, "succeeded", op.State)
		status, err := e.Status(ctx, run.RunID)
		require.NoError(t, err)
		require.Equal(t, "succeeded", status.Steps[0].State)
		resumed, err := e.Resume(ctx, run.RunID, approvals)
		require.NoError(t, err)
		require.Equal(t, "succeeded", resumed.States[0])
		require.EqualValues(t, 1, writes.Load())
	}
	apply("create", cli.Approvals{Apply: true})
	apply("noop", cli.Approvals{Apply: true})
	writeHCL(resource("a", "first", "two", ""))
	apply("update", cli.Approvals{Apply: true})
	writeHCL(resource("a", "second", "two", ""))
	p, err := e.Plan(ctx)
	require.NoError(t, err)
	require.Equal(t, "replace", p.Steps[0].Change)
	_, err = e.Apply(ctx, p, cli.Approvals{Apply: true})
	require.Error(t, err)
	apply("replace", cli.Approvals{Apply: true, Replacements: []string{"bucket.a"}})
	writeHCL(resource("a", "second", "two", "lifecycle { prevent_destroy = true }"))
	apply("binding_update", cli.Approvals{Apply: true})
	_, err = e.DestroyPlan(ctx)
	require.Error(t, err)
	writeHCL(resource("a", "second", "two", ""))
	// Explicitly remove the protection before a move or deletion.
	writeHCL(resource("a", "second", "two", "lifecycle { prevent_destroy = false }"))
	apply("binding_update", cli.Approvals{Apply: true})
	writeHCL(resource("b", "second", "two", "") + "moved {\n from = resource.bucket.a\n to = resource.bucket.b\n}\n")
	apply("move", cli.Approvals{Apply: true})
	writeHCL("")
	p, err = e.Plan(ctx)
	require.NoError(t, err)
	require.Equal(t, []string{"storage"}, p.FullDeletion)
	_, err = e.Apply(ctx, p, cli.Approvals{Apply: true})
	require.Error(t, err)
	_, err = e.Apply(ctx, p, cli.Approvals{Apply: true, FullDeletion: []string{"storage"}})
	require.NoError(t, err)
	require.EqualValues(t, 4, writes.Load())
}
