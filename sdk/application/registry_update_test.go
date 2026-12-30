package sdk

import (
	"context"
	"testing"

	"github.com/Zubrium/crico/sdk/domain/schema"
	"github.com/stretchr/testify/require"
)

func TestPublishRegistryRequiresNewVersionAndQuiescentOperations(t *testing.T) {
	ctx := context.Background()
	started, release := make(chan struct{}), make(chan struct{})
	s := mutationServer(t, func(_ context.Context, m Mutation) (MutationResult, error) {
		close(started)
		<-release
		return MutationResult{Fields: m.Desired}, nil
	}, nil)
	var next Registry
	require.NoError(t, next.RegisterResource(schema.Resource{Type: "bucket", Fields: schema.Fields{"name": schema.String().Required()}}, Handlers{
		Plan: func(context.Context, PlanRequest) (Change, error) { return Create, nil },
		Create: func(_ context.Context, m Mutation) (MutationResult, error) {
			return MutationResult{Fields: m.Desired}, nil
		},
	}))
	require.Error(t, s.UpdateRegistry(ctx, "1", &next))
	v, err := s.apply(ctx, "changes.apply", createParams())
	require.NoError(t, err)
	<-started
	require.ErrorIs(t, s.UpdateRegistry(ctx, "2", &next), ErrConflict)
	close(release)
	require.Equal(t, "succeeded", waitOperation(t, s, v.(Operation).ID).State)
	require.NoError(t, s.UpdateRegistry(ctx, "2", &next))
	require.Contains(t, call(s, `{"jsonrpc":"2.0","id":"1","method":"discovery","params":{"api_versions":["1"]}}`), `"schema_version":"2"`)
	require.Contains(t, call(s, `{"jsonrpc":"2.0","id":"1","method":"changes.plan","params":{"api_version":"1","service_id":"storage","schema_version":"1","project_id":"shop","address":"bucket.a","desired":{"kind":"resource","fields":{"name":"a"}}}}`), "SCHEMA_CHANGED")
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	require.ErrorIs(t, s.UpdateRegistry(cancelled, "3", &next), context.Canceled)
}
