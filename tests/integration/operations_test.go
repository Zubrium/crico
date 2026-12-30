package integration

import (
	"context"
	"errors"
	"github.com/Zubrium/crico/sdk/infrastructure"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Zubrium/crico/cli/application"
	"github.com/Zubrium/crico/cli/presentation"
	"github.com/Zubrium/crico/sdk/application"
	"github.com/Zubrium/crico/sdk/domain/schema"
	"github.com/stretchr/testify/require"
)

type failingSubscriber struct{}

func (failingSubscriber) Handle(context.Context, sdk.Event) error { return errors.New("offline") }

func TestAdoptExportCancelAndRedrive(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp("/tmp", "crico-operations-")
	require.NoError(t, err)
	t.Cleanup(func() { os.RemoveAll(dir) })
	var registry sdk.Registry
	started := make(chan string, 1)
	fields := map[string]any{"name": "existing", "capacity": float64(3)}
	require.NoError(t, registry.RegisterResource(schema.Resource{Type: "bucket", Fields: schema.Fields{
		"name": schema.String().Required(), "capacity": schema.Number().Required(),
	}}, sdk.Handlers{
		Plan: func(_ context.Context, r sdk.PlanRequest) (sdk.Change, error) {
			if r.Before == nil {
				return sdk.Create, nil
			}
			return sdk.Noop, nil
		},
		Adopt: func(_ context.Context, r sdk.AdoptRequest) (sdk.AdoptResult, error) {
			if r.ResourceKey != "external" || r.Revision != "v1" {
				return sdk.AdoptResult{}, sdk.ErrDenied
			}
			return sdk.AdoptResult{Fields: fields}, nil
		},
		Export: func(_ context.Context, r sdk.ExportRequest) (map[string]any, error) {
			if r.ResourceKey != "external" {
				return nil, sdk.ErrDenied
			}
			return fields, nil
		},
		Read: func(_ context.Context, b sdk.Binding) (sdk.ReadResult, error) {
			return sdk.ReadResult{Exists: true, Fields: b.Fields, Revision: b.Revision}, nil
		},
		Create: func(ctx context.Context, m sdk.Mutation) (sdk.MutationResult, error) {
			started <- m.OperationID
			<-ctx.Done()
			return sdk.MutationResult{}, ctx.Err()
		},
	}))
	store := &infrastructure.MemoryStore{}
	sub := sdk.Subscription{ID: "audit", Handler: failingSubscriber{}, MaxAttempts: 1, Delay: time.Millisecond}
	server, err := newSDKServer(sdk.Config{ServiceID: "storage", SchemaVersion: "1", Registry: &registry,
		Access: access{}, Store: store, StatusTTL: time.Hour, KeyTTL: time.Hour, Subscriptions: []sdk.Subscription{sub}})
	require.NoError(t, err)
	l, err := net.Listen("unix", filepath.Join(dir, "service.sock"))
	require.NoError(t, err)
	go server.Serve(l)
	t.Cleanup(func() { require.NoError(t, server.Stop(context.Background())) })
	require.NoError(t, os.WriteFile(filepath.Join(dir, "crico.yaml"), []byte("services: {storage: {socket: service.sock}}\n"), 0600))
	hcl := `project "shop" {}
service "storage" { schema_version = "1" }
resource "bucket" "existing" {
  service = "storage"
  name = "existing"
  capacity = 3
}
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.hcl"), []byte(hcl), 0600))
	e := cli.Engine{Adapters: presentation.DefaultAdapters(), Dir: dir}
	_, err = e.Manifest(ctx, true)
	require.NoError(t, err)
	exported, err := e.Import(ctx, "storage", "bucket.existing", "external")
	require.NoError(t, err)
	require.Contains(t, exported, "capacity")
	require.Contains(t, exported, "3")
	_, err = e.Import(ctx, "storage", "invalid", "external")
	require.Error(t, err)
	_, err = e.Import(ctx, "storage", "bucket.existing", "forbidden")
	require.Error(t, err)
	_, err = e.AdoptPlan(ctx, "storage", "invalid", "external", "v1")
	require.Error(t, err)
	_, err = e.AdoptPlan(ctx, "storage", "bucket.missing", "external", "v1")
	require.Error(t, err)
	_, err = e.Inspect(ctx, "missing", "operation")
	require.Error(t, err)
	_, err = e.Cancel(ctx, "missing", "operation", true)
	require.Error(t, err)
	_, err = e.AdoptPlan(ctx, "storage", "bucket.existing", "external", "wrong")
	require.Error(t, err)
	p, err := e.AdoptPlan(ctx, "storage", "bucket.existing", "external", "v1")
	require.NoError(t, err)
	run, err := e.Apply(ctx, p, cli.Approvals{Apply: true})
	require.NoError(t, err)
	status, err := e.Status(ctx, run.RunID)
	require.NoError(t, err)
	require.Equal(t, []string{"succeeded"}, status.States)
	require.NoError(t, sdk.Dispatch(ctx, store, sub))
	letters, err := e.DeadLetters(ctx, "storage", "audit")
	require.NoError(t, err)
	require.Len(t, letters, 1)
	_, err = e.Redrive(ctx, "storage", "audit", letters[0].Event.ID, letters[0].Generation, false)
	require.Error(t, err)
	d, err := e.Redrive(ctx, "storage", "audit", letters[0].Event.ID, letters[0].Generation, true)
	require.NoError(t, err)
	require.Equal(t, "pending", d.State)
	_, err = e.Redrive(ctx, "storage", "audit", letters[0].Event.ID, letters[0].Generation, true)
	require.Error(t, err)
	hcl += `resource "bucket" "new" {
  service = "storage"
  name = "new"
  capacity = 1
}
	`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.hcl"), []byte(hcl), 0600))
	p, err = e.Plan(ctx)
	require.NoError(t, err)
	done := make(chan error, 1)
	go func() { _, err := e.Apply(ctx, p, cli.Approvals{Apply: true}); done <- err }()
	var id string
	select {
	case id = <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	op, err := e.Inspect(ctx, "storage", id)
	require.NoError(t, err)
	require.Equal(t, "running", op.State)
	_, err = e.Inspect(ctx, "storage", "")
	require.Error(t, err)
	_, err = e.Cancel(ctx, "storage", id, false)
	require.Error(t, err)
	_, err = e.Cancel(ctx, "storage", id, true)
	require.NoError(t, err)
	require.Error(t, <-done)
}
