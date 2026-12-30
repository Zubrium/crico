package sdk

import (
	"context"
	"errors"
	"github.com/Zubrium/crico/sdk/infrastructure"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Zubrium/crico/sdk/domain/schema"
	"github.com/stretchr/testify/require"
)

func TestRegisteredFunctionsActionsAndValidation(t *testing.T) {
	ctx := context.Background()
	var registry Registry
	f := schema.Function{Name: "upper", Parameters: []schema.Parameter{{Name: "value", Field: schema.String().Required()}}, Result: schema.String()}
	fn := func(_ context.Context, args []any) (any, error) { return strings.ToUpper(args[0].(string)), nil }
	require.NoError(t, registry.RegisterFunction(f, fn))
	require.Error(t, registry.RegisterFunction(f, fn))
	bad := f
	bad.Parameters = append(bad.Parameters, bad.Parameters[0])
	require.Error(t, registry.RegisterFunction(bad, fn))
	require.Error(t, registry.RegisterFunction(f, nil))
	var called atomic.Int32
	action := schema.Action{Type: "restart", Fields: schema.Fields{"name": schema.String().Required()}}
	handler := func(_ context.Context, r ActionRequest) error {
		if r.Inputs["name"] != "web" {
			return errors.New("invalid name")
		}
		called.Add(1)
		return nil
	}
	require.NoError(t, registry.RegisterAction(action, handler))
	require.Error(t, registry.RegisterAction(action, handler))
	require.Error(t, registry.RegisterAction(schema.Action{Type: "bad", Fields: schema.Fields{"secret": schema.String().Sensitive()}}, handler))
	s, err := NewServer(Config{ServiceID: "storage", SchemaVersion: "1", Registry: &registry, Access: gate(true), Store: &infrastructure.MemoryStore{}, StatusTTL: time.Hour, KeyTTL: time.Hour})
	require.NoError(t, err)
	defer s.Close(ctx)
	v, err := s.projectCall(ctx, "functions.call", params{Name: "upper", Args: []any{"web"}})
	require.NoError(t, err)
	require.Equal(t, "WEB", v.(map[string]any)["value"])
	_, err = s.projectCall(ctx, "functions.call", params{Name: "upper", Args: []any{true}})
	require.ErrorIs(t, err, ErrConflict)
	p := params{ProjectID: "shop", Address: "action.restart.web", Change: Action, RunID: "run", StepID: "0", Key: "restart", Inputs: map[string]any{"name": "web"}}
	p.Desired.Kind, p.Desired.Fields = "action", p.Inputs
	v, err = s.projectCall(ctx, "changes.plan", p)
	require.NoError(t, err)
	require.Equal(t, Action, v.(map[string]any)["change"])
	v, err = s.projectCall(ctx, "changes.apply", p)
	require.NoError(t, err)
	require.Equal(t, "succeeded", waitOperation(t, s, v.(Operation).ID).State)
	require.EqualValues(t, 1, called.Load())
}
