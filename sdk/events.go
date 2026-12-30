package sdk

import (
	"context"
	"errors"
	"sort"
	"time"
)

type Event struct {
	Payload     map[string]any `json:"payload,omitempty"`
	ID          string         `json:"event_id"`
	Type        string         `json:"event_type"`
	Version     string         `json:"event_version"`
	At          time.Time      `json:"occurred_at"`
	ServiceID   string         `json:"service_id"`
	ProjectID   string         `json:"project_id,omitempty"`
	RunID       string         `json:"run_id,omitempty"`
	StepID      string         `json:"step_id,omitempty"`
	OperationID string         `json:"operation_id,omitempty"`
	Address     string         `json:"address,omitempty"`
}
type EventHandler interface {
	Handle(context.Context, Event) error
}
type Subscription struct {
	ID          string
	Types       []string
	Handler     EventHandler
	MaxAttempts int
	Delay       time.Duration
	Exponential bool
	MaxDelay    time.Duration
}

// Dispatch delivers persisted events with at-least-once semantics. Subscribers
// must deduplicate by event ID. The lease prevents concurrent claims until expiry.
func Dispatch(ctx context.Context, store Store, sub Subscription) error {
	if sub.ID == "" || sub.Handler == nil || sub.Delay <= 0 || sub.MaxAttempts < 0 ||
		sub.MaxAttempts == 0 && sub.MaxDelay <= 0 {
		return failure("INVALID_SUBSCRIPTION")
	}
	var key string
	var d Delivery
	now := time.Now()
	err := store.Update(ctx, func(s *State) error {
		s.Init()
		for k, v := range s.Deliveries {
			if v.Subscriber != sub.ID || v.State == "acknowledged" || v.State == "dead_letter" || v.Next.After(now) || v.Expires.After(now) {
				continue
			}
			key = k
			v.Generation++
			v.Attempts++
			v.State = "leased"
			v.Expires = now.Add(time.Minute)
			s.Deliveries[k] = v
			d = v
			break
		}
		return nil
	})
	if err != nil || key == "" {
		return err
	}
	deliveryErr := sub.Handler.Handle(ctx, d.Event)
	return store.Update(context.WithoutCancel(ctx), func(s *State) error {
		current, ok := s.Deliveries[key]
		if !ok || current.Generation != d.Generation {
			return ErrConflict
		}
		current.Expires = time.Time{}
		if deliveryErr == nil {
			current.State = "acknowledged"
		} else if sub.MaxAttempts > 0 && current.Attempts >= sub.MaxAttempts {
			current.State = "dead_letter"
		} else {
			current.State = "retry_wait"
			delay := sub.Delay
			if sub.Exponential {
				for i := 1; i < current.Attempts; i++ {
					if sub.MaxDelay > 0 && delay >= sub.MaxDelay/2 {
						delay = sub.MaxDelay
						break
					}
					if delay > time.Duration(1<<62) {
						break
					}
					delay *= 2
				}
			}
			if sub.MaxDelay > 0 && delay > sub.MaxDelay {
				delay = sub.MaxDelay
			}
			current.Next = time.Now().Add(delay)
		}
		s.Deliveries[key] = current
		return nil
	})
}

// eventCall is protected by the same product access provider as other RPCs.
func (s *Server) eventCall(ctx context.Context, method string, p params) (any, error) {
	if method == "events.dead_letters" {
		var items []Delivery
		err := s.store.View(ctx, func(st State) error {
			for _, d := range st.Deliveries {
				if d.Event.ProjectID == p.ProjectID && d.State == "dead_letter" && (p.SubscriberID == "" || d.Subscriber == p.SubscriberID) {
					items = append(items, d)
				}
			}
			return nil
		})
		if items == nil {
			items = []Delivery{}
		}
		sort.Slice(items, func(i, j int) bool {
			return items[i].Event.ID+items[i].Subscriber < items[j].Event.ID+items[j].Subscriber
		})
		if err != nil {
			return nil, err
		}
		return page(s, method, p, items)
	}
	if p.EventID == "" || p.SubscriberID == "" {
		return nil, ErrConflict
	}
	var result Delivery
	err := s.store.Update(ctx, func(st *State) error {
		k := p.SubscriberID + "\x00" + p.EventID
		d, ok := st.Deliveries[k]
		if !ok || d.Event.ProjectID != p.ProjectID || d.State != "dead_letter" || d.Generation != p.Generation {
			return ErrConflict
		}
		d.Generation++
		d.Attempts = 0
		d.State = "pending"
		d.Next = time.Time{}
		d.Expires = time.Time{}
		st.Deliveries[k] = d
		result = d
		return nil
	})
	if errors.Is(err, ErrConflict) {
		return nil, ErrConflict
	}
	return result, err
}
func enqueue(s *State, service string, op Operation, subs []Subscription, kind string) {
	e := Event{ID: eventIdentity("standard", service, op.ProjectID, op.ID, kind), Type: kind, Version: "1",
		At: time.Now().UTC(), ServiceID: service, ProjectID: op.ProjectID, RunID: op.RunID, StepID: op.StepID,
		OperationID: op.ID, Address: op.Address, Payload: map[string]any{"state": op.State, "change": op.Change}}
	deliver(s, e, subs)
	if terminal(op.State) && kind != "operation.completed" {
		e.ID = eventIdentity("standard", service, op.ProjectID, op.ID, "operation.completed")
		e.Type = "operation.completed"
		deliver(s, e, subs)
	}
}

func deliver(s *State, e Event, subs []Subscription) {
	for _, sub := range subs {
		match := len(sub.Types) == 0
		for _, t := range sub.Types {
			if t == e.Type {
				match = true
			}
		}
		if match {
			key := sub.ID + "\x00" + e.ID
			if _, exists := s.Deliveries[key]; !exists {
				s.Deliveries[key] = Delivery{Event: e, Subscriber: sub.ID, State: "pending"}
			}
		}
	}
}
