package sdk

import (
	"context"
	"github.com/Zubrium/crico/sdk/infrastructure"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Zubrium/crico/sdk/domain/schema"
	"github.com/stretchr/testify/require"
)

func TestDataPreflightAndRollback(t *testing.T) {
	ctx := context.Background()
	var registry Registry
	require.NoError(t, registry.RegisterData(schema.DataSource{
		Type: "region", Fields: schema.Fields{"name": schema.String().Required()},
		Outputs: schema.Fields{"id": schema.String().Required(), "token": schema.String().Sensitive()},
	}, func(_ context.Context, r DataRequest) (DataResult, error) {
		return DataResult{Values: map[string]any{"id": r.Arguments["name"], "token": "private"}, Revision: "1"}, nil
	}))
	var writes atomic.Int32
	require.NoError(t, registry.RegisterResource(schema.Resource{Type: "bucket", Fields: schema.Fields{"name": schema.String().Required()}}, Handlers{
		Plan: func(context.Context, PlanRequest) (Change, error) { return Create, nil },
		Create: func(_ context.Context, m Mutation) (MutationResult, error) {
			writes.Add(1)
			return MutationResult{Fields: m.Desired, RollbackRef: m.OperationID}, nil
		},
		Preflight: func(_ context.Context, r PreflightRequest) error {
			if r.Change != Create {
				return ErrConflict
			}
			return nil
		},
		Rollback: map[Change]Compensator{Create: {
			Plan: func(context.Context, CompensationRequest) (map[string]any, error) {
				return map[string]any{"effect": "delete"}, nil
			},
			Apply: func(context.Context, CompensationRequest) (MutationResult, error) {
				writes.Add(1)
				return MutationResult{}, nil
			},
		}},
	}))
	store := &infrastructure.MemoryStore{}
	s, err := NewServer(Config{ServiceID: "storage", SchemaVersion: "1", Registry: &registry, Access: gate(true), Store: store, StatusTTL: time.Hour, KeyTTL: time.Hour})
	require.NoError(t, err)
	defer s.Close(ctx)
	v, err := s.projectCall(ctx, "data.read", params{ProjectID: "shop", Address: "data.region.west", Type: "region", Arguments: map[string]any{"name": "west"}})
	require.NoError(t, err)
	require.Equal(t, []string{"token"}, v.(map[string]any)["sensitive_paths"])
	require.NotContains(t, v.(map[string]any)["values"], "token")
	_, err = s.projectCall(ctx, "data.read", params{ProjectID: "shop", Address: "data.region.west", Type: "region"})
	require.Error(t, err)
	p := createParams()
	_, err = s.projectCall(ctx, "changes.preflight", p)
	require.NoError(t, err)
	require.Zero(t, writes.Load())
	require.NoError(t, store.View(ctx, func(st State) error { require.Empty(t, st.Operations); require.Empty(t, st.Leases); return nil }))
	v, err = s.projectCall(ctx, "changes.apply", p)
	require.NoError(t, err)
	original := waitOperation(t, s, v.(Operation).ID)
	require.Equal(t, "succeeded", original.State)
	q := params{ProjectID: "shop", Address: p.Address, SourceRunID: p.RunID, SourceOperationID: original.ID, RollbackRef: original.RollbackRef}
	v, err = s.projectCall(ctx, "rollback.plan", q)
	require.NoError(t, err)
	require.Equal(t, Rollback, v.(map[string]any)["change"])
	q.RunID, q.StepID, q.Key, q.Change = "undo", "0", "undo-key", Rollback
	q.ResourceKey, q.Expected = original.Result.ResourceKey, &original.Result.Revision
	v, err = s.projectCall(ctx, "changes.apply", q)
	require.NoError(t, err)
	require.Equal(t, "succeeded", waitOperation(t, s, v.(Operation).ID).State)
	v, err = s.projectCall(ctx, "rollback.plan", q)
	require.NoError(t, err)
	require.Equal(t, "completed", v.(map[string]any)["change"])
	require.EqualValues(t, 2, writes.Load())
	q.SourceRunID = "another"
	_, err = s.projectCall(ctx, "rollback.plan", q)
	require.Error(t, err)
}

func TestServiceParallelismRejectsBeforeHandler(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	s := mutationServer(t, func(ctx context.Context, m Mutation) (MutationResult, error) {
		close(started)
		<-release
		return MutationResult{Fields: m.Desired}, nil
	}, nil)
	p := createParams()
	v, err := s.projectCall(context.Background(), "changes.apply", p)
	require.NoError(t, err)
	<-started
	p.Address, p.Key = "bucket.other", "other"
	_, err = s.projectCall(context.Background(), "changes.apply", p)
	require.ErrorIs(t, err, ErrConflict)
	close(release)
	require.Equal(t, "succeeded", waitOperation(t, s, v.(Operation).ID).State)
}
