package sdk

import (
	"context"
	"github.com/Zubrium/crico/sdk/infrastructure"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLeaseFencing(t *testing.T) {
	ctx := context.Background()
	store := &infrastructure.MemoryStore{}
	now := time.Unix(100, 0)
	old, err := AcquireLeases(ctx, store, []LeaseRequest{{Project: "p", Resource: "bucket.a", Owner: "old"}}, now, time.Second)
	require.NoError(t, err)
	_, err = AcquireLeases(ctx, store, []LeaseRequest{{Project: "p", Owner: "project"}}, now, time.Second)
	require.ErrorIs(t, err, ErrConflict)
	fresh, err := AcquireLeases(ctx, store, []LeaseRequest{{Project: "p", Resource: "bucket.a", Owner: "new"}}, now.Add(2*time.Second), time.Second)
	require.NoError(t, err)
	require.Greater(t, fresh[0].Generation, old[0].Generation)
	require.ErrorIs(t, ReleaseLeases(ctx, store, old, now.Add(2*time.Second)), ErrConflict)
	require.ErrorIs(t, WithLeases(ctx, store, old, now.Add(2*time.Second), func(*State) error { t.Fatal("stale owner committed"); return nil }), ErrConflict)
	require.NoError(t, ReleaseLeases(ctx, store, fresh, now.Add(2*time.Second)))
}
func TestIndependentRetention(t *testing.T) {
	ctx := context.Background()
	s := mutationServer(t, func(_ context.Context, m Mutation) (MutationResult, error) {
		return MutationResult{Fields: m.Desired}, nil
	}, nil)
	v, err := s.projectCall(ctx, "changes.apply", createParams())
	require.NoError(t, err)
	op := waitOperation(t, s, v.(Operation).ID)
	require.NoError(t, s.Prune(ctx, op.Finished.Add(s.statusTTL+time.Second)))
	_, err = s.projectCall(ctx, "operations.status", params{ProjectID: "shop", Key: "key"})
	require.ErrorIs(t, err, ErrUnknown)
	_, err = s.projectCall(ctx, "changes.apply", createParams())
	require.ErrorIs(t, err, ErrUnknown)
	list, err := s.projectCall(ctx, "operations.list", params{ProjectID: "shop", RunID: "run"})
	require.NoError(t, err)
	require.Equal(t, false, list.(map[string]any)["complete"])
}
func TestReconcileUnknownWithoutRepeatingMutation(t *testing.T) {
	ctx := context.Background()
	s := mutationServer(t, func(context.Context, Mutation) (MutationResult, error) { return MutationResult{}, ErrUnknown }, nil)
	s.reconciler = func(_ context.Context, _ Operation, p Pending) (Reconciliation, error) {
		return Reconciliation{State: "succeeded", Result: MutationResult{Fields: p.Inputs}}, nil
	}
	v, err := s.projectCall(ctx, "changes.apply", createParams())
	require.NoError(t, err)
	op := waitOperation(t, s, v.(Operation).ID)
	require.Equal(t, "unknown", op.State)
	// The worker may still be unwinding after committing its status.
	var reconciled Operation
	require.Eventually(t, func() bool { reconciled, err = s.Reconcile(ctx, op.ID); return err == nil }, time.Second, time.Millisecond)
	require.Equal(t, "succeeded", reconciled.State)
	require.NotNil(t, reconciled.Result)
}
