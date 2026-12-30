package sdk

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestApplyRejectsInvalidIntentsAndPreservesBindings(t *testing.T) {
	ctx := context.Background()
	s := mutationServer(t, func(_ context.Context, m Mutation) (MutationResult, error) {
		return MutationResult{Fields: m.Desired}, nil
	}, nil)
	for _, change := range []func(*params){
		func(p *params) { p.RunID = "" },
		func(p *params) { p.StepID = "" },
		func(p *params) { p.Key = "" },
		func(p *params) { p.Address = "" },
		func(p *params) { p.Address = "missing.name" },
		func(p *params) { p.Change = "invalid" },
		func(p *params) { p.Change = Replace },
		func(p *params) { p.Change = Adopt },
		func(p *params) { p.Change = Action },
		func(p *params) { p.Inputs = map[string]any{"unexpected": true} },
	} {
		p := createParams()
		change(&p)
		_, err := s.apply(ctx, "changes.apply", p)
		require.Error(t, err, "%+v", p)
	}
	v, err := s.apply(ctx, "changes.apply", createParams())
	require.NoError(t, err)
	created := waitOperation(t, s, v.(Operation).ID)
	require.Equal(t, "succeeded", created.State)
	p := createParams()
	p.Change, p.Key, p.ResourceKey = Update, "update", created.Result.ResourceKey
	p.Expected = &created.Result.Revision
	p.Inputs = map[string]any{"name": "updated"}
	v, err = s.apply(ctx, "changes.apply", p)
	require.NoError(t, err)
	updated := waitOperation(t, s, v.(Operation).ID)
	require.Equal(t, "succeeded", updated.State)
	p.Change, p.Key, p.Expected = BindingUpdate, "protect", &updated.Result.Revision
	p.PreventDestroy, p.ProtectSet = true, true
	v, err = s.apply(ctx, "changes.apply", p)
	require.NoError(t, err)
	protected := waitOperation(t, s, v.(Operation).ID)
	require.True(t, protected.Result.PreventDestroy)
	p.Change, p.Key, p.Expected = Delete, "delete", &protected.Result.Revision
	_, err = s.apply(ctx, "changes.apply", p)
	require.ErrorIs(t, err, ErrDenied)
	p.Change, p.Key, p.Address, p.From = Move, "move", "bucket.renamed", "bucket.assets"
	v, err = s.apply(ctx, "changes.apply", p)
	require.NoError(t, err)
	require.Equal(t, "succeeded", waitOperation(t, s, v.(Operation).ID).State)
	p.Change, p.Key, p.From = BindingUpdate, "unprotect", ""
	p.Expected, p.PreventDestroy, p.ProtectSet = &protected.Result.Revision, false, true
	_, err = s.apply(ctx, "changes.apply", p)
	require.ErrorIs(t, err, ErrConflict)
	p.Address, p.Expected = "bucket.renamed", nil
	_, err = s.apply(ctx, "changes.apply", p)
	require.ErrorIs(t, err, ErrConflict)
	p.Change, p.From = Move, "other.source"
	_, err = s.apply(ctx, "changes.apply", p)
	require.ErrorIs(t, err, ErrConflict)
	p.Change, p.From = Move, p.Address
	_, err = s.apply(ctx, "changes.apply", p)
	require.ErrorIs(t, err, ErrConflict)
	p.Change, p.From, p.Address = Action, "", "action.missing.web"
	_, err = s.apply(ctx, "changes.apply", p)
	require.ErrorIs(t, err, ErrUnsupported)
	p.Address = "action.invalid"
	_, err = s.apply(ctx, "changes.apply", p)
	require.ErrorIs(t, err, ErrConflict)
	_, err = s.apply(ctx, "other", createParams())
	require.ErrorIs(t, err, ErrUnsupported)
}

func TestApplyGuardsProtectedAndImmutableFields(t *testing.T) {
	ctx := context.Background()
	handler := func(_ context.Context, m Mutation) (MutationResult, error) {
		return MutationResult{Fields: m.Desired}, nil
	}
	s := mutationServer(t, handler, nil)
	entry := s.types["bucket"]
	field := entry.resource.Fields["name"]
	field.Replace = true
	entry.resource.Fields["name"] = field
	entry.handlers.Replace = handler
	entry.handlers.ReplacementOrder = "create_before_delete"
	entry.handlers.Adopt = func(context.Context, AdoptRequest) (AdoptResult, error) { return AdoptResult{}, nil }
	s.types["bucket"] = entry
	v, err := s.apply(ctx, "changes.apply", createParams())
	require.NoError(t, err)
	created := waitOperation(t, s, v.(Operation).ID)
	p := createParams()
	p.Change, p.Key, p.ResourceKey, p.Expected = Update, "update", created.Result.ResourceKey, &created.Result.Revision
	p.Inputs = map[string]any{"name": "immutable"}
	_, err = s.apply(ctx, "changes.apply", p)
	require.ErrorIs(t, err, ErrConflict)
	p.Change, p.PreventDestroy = Replace, true
	_, err = s.apply(ctx, "changes.apply", p)
	require.ErrorIs(t, err, ErrDenied)
	p.Change, p.PreventDestroy, p.ProtectSet = BindingUpdate, false, false
	_, err = s.apply(ctx, "changes.apply", p)
	require.ErrorIs(t, err, ErrConflict)
	p.Change, p.Key, p.Revision = Adopt, "adopt", &created.Result.Revision
	_, err = s.apply(ctx, "resources.adopt", p)
	require.ErrorIs(t, err, ErrConflict)
	other := createParams()
	other.Address, other.Key = "bucket.other", "other"
	v, err = s.apply(ctx, "changes.apply", other)
	require.NoError(t, err)
	waitOperation(t, s, v.(Operation).ID)
	p.Change, p.Key, p.From, p.Address = Move, "move", "bucket.assets", "bucket.other"
	_, err = s.apply(ctx, "changes.apply", p)
	require.ErrorIs(t, err, ErrConflict)
}
