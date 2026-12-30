package sdk

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIndependentBatchConflictsAndReplay(t *testing.T) {
	ctx := context.WithValue(context.Background(), accessRequestKey{}, AccessRequest{})
	s := mutationServer(t, func(_ context.Context, m Mutation) (MutationResult, error) {
		return MutationResult{Fields: m.Desired}, nil
	}, nil)
	v, err := s.apply(ctx, "changes.apply", createParams())
	require.NoError(t, err)
	original := waitOperation(t, s, v.(Operation).ID)
	s.batchGroup = &BatchGroup{MaxSize: 10, Types: []string{"bucket"}, Apply: func(_ context.Context, items []GroupMutation) map[string]BatchResult {
		require.Len(t, items, 1)
		return map[string]BatchResult{items[0].StepID: {Result: MutationResult{Fields: items[0].Desired}}}
	}}
	wrong := "stale"
	a := params{API: "1", ID: s.id, Schema: s.version, ProjectID: "shop", RunID: "batch",
		StepID: "a", Key: "a", Address: "bucket.assets", Change: Update, ResourceKey: original.Result.ResourceKey,
		Expected: &wrong, Inputs: map[string]any{"name": "new"}}
	b := a
	b.StepID, b.Key, b.Address, b.Change, b.ResourceKey, b.Expected = "b", "b", "bucket.other", Create, "", nil
	p := params{API: "1", ProjectID: "shop", RunID: "batch", GroupID: "group", GroupItems: []params{a, b}}
	v, err = s.applyGroup(ctx, p, true)
	require.NoError(t, err)
	ops := v.(map[string]any)["operations"].([]Operation)
	require.Equal(t, "failed", ops[0].State)
	require.Equal(t, "succeeded", waitOperation(t, s, ops[1].ID).State)
	v, err = s.applyGroup(ctx, p, true)
	require.NoError(t, err)
	replay := v.(map[string]any)["operations"].([]Operation)
	require.Equal(t, ops[0].ID, replay[0].ID)
	require.Equal(t, ops[1].ID, replay[1].ID)
	p.GroupItems[1].Inputs = map[string]any{"name": "different"}
	_, err = s.applyGroup(ctx, p, true)
	require.ErrorIs(t, err, ErrConflict)
	p.GroupItems[1] = a
	_, err = s.applyGroup(ctx, p, true)
	require.ErrorIs(t, err, ErrConflict)
	_, err = s.applyGroup(context.Background(), p, true)
	require.ErrorIs(t, err, ErrDenied)
}

func TestBatchMissingResultRemainsUnknown(t *testing.T) {
	ctx := context.WithValue(context.Background(), accessRequestKey{}, AccessRequest{})
	s := mutationServer(t, func(context.Context, Mutation) (MutationResult, error) { return MutationResult{}, nil }, nil)
	s.batchGroup = &BatchGroup{MaxSize: 2, Types: []string{"bucket"}, Apply: func(context.Context, []GroupMutation) map[string]BatchResult {
		return nil
	}}
	a := createParams()
	a.API, a.ID, a.Schema = "1", s.id, s.version
	b := a
	b.Address, b.StepID, b.Key = "bucket.other", "other", "other"
	p := params{API: "1", ProjectID: "shop", RunID: "run", GroupID: "batch", GroupItems: []params{a, b}}
	v, err := s.applyGroup(ctx, p, true)
	require.NoError(t, err)
	for _, op := range v.(map[string]any)["operations"].([]Operation) {
		require.Equal(t, "unknown", waitOperation(t, s, op.ID).State)
	}
}
