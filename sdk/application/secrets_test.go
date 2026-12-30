package sdk

import (
	"context"
	"encoding/json"
	"github.com/Zubrium/crico/sdk/infrastructure"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zubrium/crico/sdk/domain/schema"
	"github.com/stretchr/testify/require"
)

func TestSecretBindingsAndRedaction(t *testing.T) {
	var registry Registry
	var mu sync.Mutex
	var actual map[string]any
	require.NoError(t, registry.RegisterResource(schema.Resource{Type: "account", Fields: schema.Fields{
		"name": schema.String().Required(), "password": schema.String().Sensitive().Required(),
	}}, Handlers{
		Plan: func(_ context.Context, r PlanRequest) (Change, error) { return Create, nil },
		Read: func(_ context.Context, b Binding) (ReadResult, error) {
			mu.Lock()
			defer mu.Unlock()
			return ReadResult{Exists: actual != nil, Fields: actual, Revision: b.Revision}, nil
		},
		Create: func(_ context.Context, m Mutation) (MutationResult, error) {
			mu.Lock()
			actual = m.Desired
			mu.Unlock()
			return MutationResult{Fields: m.Desired}, nil
		},
	}))
	cfg := Config{ServiceID: "accounts", SchemaVersion: "1", Registry: &registry, Access: gate(true),
		Store: &infrastructure.MemoryStore{}, StatusTTL: time.Hour, KeyTTL: time.Hour, SecretKey: []byte(strings.Repeat("k", 32))}
	withoutKey := cfg
	withoutKey.SecretKey = nil
	_, err := NewServer(withoutKey)
	require.Error(t, err)
	s, err := NewServer(cfg)
	require.NoError(t, err)
	defer s.Close(context.Background())
	ctx := context.Background()
	p := params{ProjectID: "shop", Address: "account.web", RunID: "run", StepID: "0", Key: "key", Change: Create,
		Inputs: map[string]any{"name": "web", "password": "private-value"}}
	_, err = s.projectCall(ctx, "changes.apply", p)
	require.ErrorIs(t, err, ErrConflict)
	v, err := s.projectCall(ctx, "secrets.bind", params{ProjectID: p.ProjectID, Address: p.Address, Inputs: map[string]any{"password": "private-value"}})
	require.NoError(t, err)
	p.SecretBindings = v.(map[string]any)["bindings"].(map[string]string)
	plan := params{ProjectID: p.ProjectID, Address: p.Address}
	plan.Desired.Kind, plan.Desired.Fields = "resource", p.Inputs
	v, err = s.projectCall(ctx, "changes.plan", plan)
	require.NoError(t, err)
	data, err := json.Marshal(v)
	require.NoError(t, err)
	require.NotContains(t, string(data), "private-value")
	v, err = s.projectCall(ctx, "changes.apply", p)
	require.NoError(t, err)
	op := waitOperation(t, s, v.(Operation).ID)
	require.Equal(t, "succeeded", op.State)
	data, err = json.Marshal(op)
	require.NoError(t, err)
	require.NotContains(t, string(data), "private-value")
	require.NoError(t, s.store.View(ctx, func(st State) error {
		data, err := json.Marshal(st)
		require.NoError(t, err)
		require.NotContains(t, string(data), "private-value")
		return nil
	}))
	p.Inputs["password"] = "changed"
	_, err = s.projectCall(ctx, "changes.apply", p)
	require.ErrorIs(t, err, ErrConflict)
	plan.Desired.Fields["password"] = "private-value"
	v, err = s.projectCall(ctx, "changes.plan", plan)
	require.NoError(t, err)
	require.Equal(t, Noop, v.(map[string]any)["change"])
}
