package sdk

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Exercise the actual SDK decoder and middleware with every versioned example.
// Handler behavior is covered separately by product integration tests.
func TestRPCFixtures(t *testing.T) {
	s := server(t, true)
	defer s.Close(context.Background())
	files, err := filepath.Glob("../../contracts/v1/examples/*.request.json")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			body, err := os.ReadFile(file)
			require.NoError(t, err)
			response, err := os.ReadFile(strings.TrimSuffix(file, ".request.json") + ".response.json")
			require.NoError(t, err)
			var pair struct{ Result json.RawMessage }
			require.NoError(t, json.Unmarshal(response, &pair))
			s.rpcMiddleware = []RPCMiddleware{func(_ context.Context, _ RPCInfo, _ RPCNext) (any, error) { return pair.Result, nil }}
			require.JSONEq(t, string(response), call(s, string(body)))
			s.rpcMiddleware = nil
			invalid, err := os.ReadFile(strings.TrimSuffix(file, ".request.json") + ".invalid.json")
			require.NoError(t, err)
			require.Contains(t, call(s, string(invalid)), `"error"`)
		})
	}
}

func TestRPCFailureContextAndMissingBaseline(t *testing.T) {
	ctx := context.Background()
	s := server(t, true)
	defer s.Close(ctx)
	require.NoError(t, s.store.Update(ctx, func(st *State) error {
		st.Init()
		st.Bindings["b"] = Binding{Address: "bucket.b", ResourceKey: "b", Revision: "1", ProjectID: "shop", Fields: map[string]any{"name": "b"}}
		st.Operations["op"] = Operation{ID: "op", Address: "bucket.b", RunID: "run", StepID: "step", State: "failed", ProjectID: "shop", Failure: "REVISION_CONFLICT"}
		return nil
	}))
	_, err := s.projectCall(ctx, "resources.drift", params{ProjectID: "shop", ResourceKey: "b"})
	require.ErrorIs(t, err, ErrUnknown)
	raw, err := s.projectCall(ctx, "operations.status", params{ProjectID: "shop", OperationID: "op"})
	require.NoError(t, err)
	failure := raw.(Operation).FailureDetails
	require.NotNil(t, failure)
	require.Equal(t, "conflict", failure.Category)
	require.Equal(t, "step", failure.Context["step_id"])
	require.False(t, failure.Retryable)
	_, err = s.projectCall(ctx, "operations.status", params{ProjectID: "other", OperationID: "op"})
	require.ErrorIs(t, err, ErrConflict)
}
