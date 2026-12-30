package sdk

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCompletionRejectsUnconfirmedEffects(t *testing.T) {
	ctx := context.Background()
	s := mutationServer(t, func(context.Context, Mutation) (MutationResult, error) { return MutationResult{}, nil }, nil)
	entry := s.types["bucket"]
	entry.handlers.ReplacementOrder = "delete_before_create"
	s.types["bucket"] = entry
	for _, tc := range []struct {
		name    string
		change  Change
		source  Change
		handler MutationHandler
		expired bool
		want    string
	}{
		{"panic", Create, "", func(context.Context, Mutation) (MutationResult, error) { panic("failed") }, false, "unknown"},
		{"error", Create, "", func(context.Context, Mutation) (MutationResult, error) { return MutationResult{}, errors.New("failed") }, false, "failed"},
		{"failed compensation", Rollback, Create, func(context.Context, Mutation) (MutationResult, error) {
			return MutationResult{}, errors.New("failed")
		}, false, "failed"},
		{"unconfirmed replacement", Replace, "", func(context.Context, Mutation) (MutationResult, error) { return MutationResult{}, nil }, false, "unknown"},
		{"invalid adoption", Adopt, "", func(context.Context, Mutation) (MutationResult, error) {
			return MutationResult{Fields: map[string]any{}}, nil
		}, false, "failed"},
		{"invalid compensation", Rollback, Update, func(context.Context, Mutation) (MutationResult, error) {
			return MutationResult{Fields: map[string]any{}}, nil
		}, false, "unknown"},
		{"restored object", Rollback, Delete, func(context.Context, Mutation) (MutationResult, error) {
			return MutationResult{Fields: map[string]any{"name": "restored"}}, nil
		}, false, "succeeded"},
		{"default fields", Create, "", func(context.Context, Mutation) (MutationResult, error) {
			return MutationResult{}, nil
		}, false, "succeeded"},
		{"invalid output", Create, "", func(context.Context, Mutation) (MutationResult, error) {
			return MutationResult{Outputs: map[string]any{"undeclared": "value"}}, nil
		}, false, "unknown"},
		{"unsupported compensation", Rollback, "invalid", func(context.Context, Mutation) (MutationResult, error) { return MutationResult{}, nil }, false, "unknown"},
		{"expired lease", Create, "", func(context.Context, Mutation) (MutationResult, error) {
			return MutationResult{Fields: map[string]any{"name": "a"}}, nil
		}, true, "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op := Operation{ID: id(), ProjectID: "shop", RunID: "run", Address: "bucket.a", Change: tc.change, State: "running"}
			var lease LeaseToken
			require.NoError(t, s.store.Update(ctx, func(st *State) error {
				st.Init()
				var err error
				lease, err = acquire(st, LeaseRequest{Project: "shop", Resource: op.ID, Owner: op.ID}, time.Now(), time.Minute)
				if err != nil {
					return err
				}
				if tc.expired {
					l := st.Leases[lease.Key]
					l.Expires = time.Now().Add(-time.Second)
					st.Leases[lease.Key] = l
				}
				st.Operations[op.ID], st.OperationLeases[op.ID] = op, lease
				return nil
			}))
			p := params{ProjectID: "shop", Address: "bucket.a", Change: tc.change, SourceChange: tc.source, Inputs: map[string]any{"name": "a"}}
			var before *Binding
			if tc.source == Delete {
				before = &Binding{ResourceKey: "original", Revision: "2", PreventDestroy: true,
					Dependencies: []Ref{{ServiceID: "storage", ResourceKey: "parent"}}}
			}
			s.finish(ctx, p, op, before, tc.handler, lease)
			require.NoError(t, s.store.View(ctx, func(st State) error {
				require.Equal(t, tc.want, st.Operations[op.ID].State)
				return nil
			}))
		})
	}
}
