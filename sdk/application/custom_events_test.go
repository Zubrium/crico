package sdk

import (
	"context"
	"errors"
	"github.com/Zubrium/crico/sdk/infrastructure"
	"testing"
	"time"

	"github.com/Zubrium/crico/sdk/domain/schema"
	"github.com/stretchr/testify/require"
)

func TestVersionedEventsAndStableDelivery(t *testing.T) {
	ctx := context.Background()
	var registry Registry
	require.NoError(t, registry.RegisterResource(schema.Resource{Type: "bucket", Fields: schema.Fields{"name": schema.String().Required()}}, Handlers{
		Plan: func(context.Context, PlanRequest) (Change, error) { return Create, nil },
		Create: func(_ context.Context, m Mutation) (MutationResult, error) {
			return MutationResult{Fields: m.Desired}, nil
		},
	}))
	def := schema.Event{Type: "storage.quota_changed", Version: "1", Fields: schema.Fields{"name": schema.String().Required()}}
	require.NoError(t, registry.RegisterEvent(def))
	require.Error(t, registry.RegisterEvent(def))
	require.Error(t, registry.RegisterEvent(schema.Event{Type: "resource.created", Version: "1", Fields: schema.Fields{}}))
	require.Error(t, registry.RegisterEvent(schema.Event{Type: "storage.secret", Version: "1", Fields: schema.Fields{"token": schema.String().Sensitive()}}))
	sub := Subscription{ID: "audit", Handler: eventFunc(func(context.Context, Event) error { return errors.New("offline") }),
		Delay: time.Millisecond, MaxDelay: time.Second, Exponential: true}
	store := &infrastructure.MemoryStore{}
	s, err := NewServer(Config{ServiceID: "storage", SchemaVersion: "1", Registry: &registry, Access: gate(true),
		Store: store, StatusTTL: time.Hour, KeyTTL: time.Hour, Subscriptions: []Subscription{sub}})
	require.NoError(t, err)
	defer s.Close(ctx)
	first, err := s.PublishEvent(ctx, "shop", "event-1", def.Type, "1", map[string]any{"name": "a"})
	require.NoError(t, err)
	repeat, err := s.PublishEvent(ctx, "shop", "event-1", def.Type, "1", map[string]any{"name": "a"})
	require.NoError(t, err)
	require.Equal(t, first, repeat)
	_, err = s.PublishEvent(ctx, "shop", "event-1", def.Type, "1", map[string]any{"name": "other"})
	require.ErrorIs(t, err, ErrConflict)
	_, err = s.PublishEvent(ctx, "shop", "event-2", def.Type, "2", map[string]any{"name": "a"})
	require.ErrorIs(t, err, ErrConflict)
	_, err = s.PublishEvent(ctx, "shop", "event-2", def.Type, "1", map[string]any{"name": true})
	require.ErrorIs(t, err, ErrConflict)
	raw, err := s.apply(ctx, "changes.apply", createParams())
	require.NoError(t, err)
	op := waitOperation(t, s, raw.(Operation).ID)
	require.NoError(t, store.View(ctx, func(st State) error {
		kinds := map[string]string{}
		for _, d := range st.Deliveries {
			if d.Event.OperationID == op.ID {
				kinds[d.Event.Type] = d.Event.ID
			}
		}
		require.Len(t, kinds, 3)
		require.NotEqual(t, kinds["resource.created"], kinds["operation.completed"])
		require.NotEmpty(t, kinds["operation.accepted"])
		return nil
	}))
	require.NoError(t, Dispatch(ctx, store, sub))
	require.NoError(t, store.View(ctx, func(st State) error {
		retries := 0
		for _, d := range st.Deliveries {
			if d.State == "retry_wait" {
				retries++
			}
		}
		require.Equal(t, 1, retries)
		return nil
	}))
}
