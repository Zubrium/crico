package sdk

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestConsistentInventoryPages(t *testing.T) {
	s := mutationServer(t, func(_ context.Context, m Mutation) (MutationResult, error) {
		return MutationResult{Fields: m.Desired}, nil
	}, nil)
	s.pageSize = 1
	ctx := context.Background()
	require.NoError(t, s.store.Update(ctx, func(st *State) error {
		st.Init()
		for _, name := range []string{"c", "a", "b"} {
			st.Bindings[name] = Binding{ProjectID: "shop", Address: "bucket." + name, ResourceKey: name, Revision: "1"}
		}
		return nil
	}))
	p := params{ProjectID: "shop"}
	v, err := s.projectCall(ctx, "resources.list", p)
	require.NoError(t, err)
	first := v.(map[string]any)
	require.Equal(t, "bucket.a", first["items"].([]Binding)[0].Address)
	p.Cursor = first["next_cursor"].(string)
	v, err = s.projectCall(ctx, "resources.list", p)
	require.NoError(t, err)
	second := v.(map[string]any)
	require.Equal(t, "bucket.b", second["items"].([]Binding)[0].Address)
	p.Cursor = second["next_cursor"].(string)
	v, err = s.projectCall(ctx, "resources.list", p)
	require.NoError(t, err)
	require.Nil(t, v.(map[string]any)["next_cursor"])
	require.Equal(t, "bucket.c", v.(map[string]any)["items"].([]Binding)[0].Address)
	p.ProjectID = "another"
	_, err = s.projectCall(ctx, "resources.list", p)
	require.ErrorIs(t, err, ErrConflict)
	p.ProjectID = "shop"
	p.Cursor += "x"
	_, err = s.projectCall(ctx, "resources.list", p)
	require.ErrorIs(t, err, ErrConflict)
	p.Cursor = first["next_cursor"].(string)
	require.NoError(t, s.store.Update(ctx, func(st *State) error {
		delete(st.Bindings, "c")
		return nil
	}))
	_, err = s.projectCall(ctx, "resources.list", p)
	require.ErrorIs(t, err, ErrConflict)
	_, err = s.readCursor("not-a-cursor")
	require.ErrorIs(t, err, ErrConflict)
}

func TestOperationPagesAreScoped(t *testing.T) {
	s := mutationServer(t, func(_ context.Context, m Mutation) (MutationResult, error) {
		return MutationResult{Fields: m.Desired}, nil
	}, nil)
	s.pageSize = 1
	ctx := context.Background()
	require.NoError(t, s.store.Update(ctx, func(st *State) error {
		st.Init()
		for _, id := range []string{"a", "b"} {
			st.Operations[id] = Operation{ID: id, ProjectID: "shop", RunID: "run", State: "succeeded"}
		}
		return nil
	}))
	p := params{ProjectID: "shop", RunID: "run"}
	v, err := s.projectCall(ctx, "operations.list", p)
	require.NoError(t, err)
	require.Equal(t, true, v.(map[string]any)["complete"])
	p.Cursor = v.(map[string]any)["next_cursor"].(string)
	p.RunID = "other"
	_, err = s.projectCall(ctx, "operations.list", p)
	require.ErrorIs(t, err, ErrConflict)
	p.RunID = "run"
	v, err = s.projectCall(ctx, "operations.list", p)
	require.NoError(t, err)
	require.Nil(t, v.(map[string]any)["next_cursor"])
}
