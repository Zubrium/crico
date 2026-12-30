package sdk

import (
	"context"
	"errors"
	"github.com/Zubrium/crico/sdk/infrastructure"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Zubrium/crico/sdk/domain/schema"
	"github.com/stretchr/testify/require"
)

func mutationServer(t *testing.T, handler MutationHandler, subs []Subscription) *Server {
	t.Helper()
	var r Registry
	require.NoError(t, r.RegisterResource(schema.Resource{Type: "bucket", Fields: schema.Fields{"name": schema.String().Required()}}, Handlers{
		Plan:   func(context.Context, PlanRequest) (Change, error) { return Create, nil },
		Create: handler, Update: handler, Delete: handler,
	}))
	s, err := NewServer(Config{ServiceID: "storage", SchemaVersion: "1", Registry: &r, Access: gate(true), Store: &infrastructure.MemoryStore{}, StatusTTL: time.Hour, KeyTTL: 2 * time.Hour, Subscriptions: subs})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close(context.Background())) })
	return s
}
func createParams() params {
	p := params{ProjectID: "shop", Address: "bucket.assets", RunID: "run", StepID: "step", Key: "key", Change: Create, Inputs: map[string]any{"name": "assets"}}
	return p
}
func waitOperation(t *testing.T, s *Server, id string) Operation {
	t.Helper()
	var op Operation
	require.Eventually(t, func() bool {
		v, err := s.projectCall(context.Background(), "operations.status", params{ProjectID: "shop", OperationID: id})
		if err != nil {
			return false
		}
		op = v.(Operation)
		return op.State != "running" && op.State != "cancel_requested"
	}, 2*time.Second, 5*time.Millisecond)
	return op
}
func TestIdempotencyAndCancellation(t *testing.T) {
	var count atomic.Int32
	started := make(chan struct{})
	s := mutationServer(t, func(ctx context.Context, m Mutation) (MutationResult, error) {
		count.Add(1)
		close(started)
		<-ctx.Done()
		return MutationResult{}, ctx.Err()
	}, nil)
	p := createParams()
	raw, err := s.projectCall(context.Background(), "changes.apply", p)
	require.NoError(t, err)
	op := raw.(Operation)
	<-started
	again, err := s.projectCall(context.Background(), "changes.apply", p)
	require.NoError(t, err)
	require.Equal(t, op.ID, again.(Operation).ID)
	p.Inputs = map[string]any{"name": "other"}
	_, err = s.projectCall(context.Background(), "changes.apply", p)
	require.Error(t, err)
	_, err = s.projectCall(context.Background(), "operations.cancel", params{ProjectID: "other", OperationID: op.ID})
	require.Error(t, err)
	_, err = s.projectCall(context.Background(), "operations.cancel", params{ProjectID: "shop", OperationID: op.ID})
	require.NoError(t, err)
	require.Equal(t, "cancelled", waitOperation(t, s, op.ID).State)
	require.EqualValues(t, 1, count.Load())
}
func TestRevisionAndUnknown(t *testing.T) {
	s := mutationServer(t, func(_ context.Context, m Mutation) (MutationResult, error) {
		if m.Address == "bucket.unknown" {
			return MutationResult{}, ErrUnknown
		}
		return MutationResult{Fields: m.Desired}, nil
	}, nil)
	p := createParams()
	raw, err := s.projectCall(context.Background(), "changes.apply", p)
	require.NoError(t, err)
	op := waitOperation(t, s, raw.(Operation).ID)
	require.Equal(t, "succeeded", op.State)
	p.Change = Update
	p.Key = "update"
	p.ResourceKey = op.Result.ResourceKey
	wrong := "wrong"
	p.Expected = &wrong
	_, err = s.projectCall(context.Background(), "changes.apply", p)
	require.ErrorIs(t, err, ErrConflict)
	p = createParams()
	p.Address = "bucket.unknown"
	p.Key = "unknown"
	raw, err = s.projectCall(context.Background(), "changes.apply", p)
	require.NoError(t, err)
	require.Equal(t, "unknown", waitOperation(t, s, raw.(Operation).ID).State)
	p.Key = "new"
	_, err = s.projectCall(context.Background(), "changes.apply", p)
	require.ErrorIs(t, err, ErrConflict)
}

type eventFunc func(context.Context, Event) error

func (f eventFunc) Handle(ctx context.Context, e Event) error { return f(ctx, e) }
func TestDeliveryIsolationAndRedrive(t *testing.T) {
	bad := Subscription{ID: "bad", Handler: eventFunc(func(context.Context, Event) error { return errors.New("offline") }), MaxAttempts: 1, Delay: time.Millisecond}
	good := Subscription{ID: "good", Handler: eventFunc(func(context.Context, Event) error { return nil }), MaxAttempts: 1, Delay: time.Millisecond}
	s := mutationServer(t, func(_ context.Context, m Mutation) (MutationResult, error) {
		return MutationResult{Fields: m.Desired}, nil
	}, []Subscription{bad, good})
	v, err := s.projectCall(context.Background(), "changes.apply", createParams())
	require.NoError(t, err)
	waitOperation(t, s, v.(Operation).ID)
	require.NoError(t, Dispatch(context.Background(), s.store, bad))
	require.NoError(t, Dispatch(context.Background(), s.store, good))
	v, err = s.eventCall(context.Background(), "events.dead_letters", params{ProjectID: "shop"})
	require.NoError(t, err)
	items := v.(map[string]any)["items"].([]Delivery)
	require.Len(t, items, 1)
	require.Equal(t, "bad", items[0].Subscriber)
	d := items[0]
	p := params{ProjectID: "shop", SubscriberID: d.Subscriber, EventID: d.Event.ID, Generation: d.Generation}
	v, err = s.eventCall(context.Background(), "events.redrive", p)
	require.NoError(t, err)
	require.Equal(t, d.Event.ID, v.(Delivery).Event.ID)
	_, err = s.eventCall(context.Background(), "events.redrive", p)
	require.ErrorIs(t, err, ErrConflict)
}
