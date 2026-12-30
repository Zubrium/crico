package sdk

import (
	"context"
	"github.com/Zubrium/crico/sdk/domain"
	"log/slog"
	"time"
)

type Observation = domain.Observation

type Observer interface {
	Observe(context.Context, Observation)
}

type ObserverFunc func(context.Context, Observation)

func (f ObserverFunc) Observe(ctx context.Context, o Observation) { f(ctx, o) }

// SlogObserver writes safe observations to a structured Go logger.
type SlogObserver struct{ Logger *slog.Logger }

func (o SlogObserver) Observe(ctx context.Context, v Observation) {
	if o.Logger != nil {
		o.Logger.InfoContext(ctx, "crico", "kind", v.Kind, "request_id", v.RequestID,
			"method", v.Method, "service_id", v.ServiceID, "project_id", v.ProjectID,
			"run_id", v.RunID, "step_id", v.StepID, "operation_id", v.OperationID,
			"address", v.Address, "state", v.State, "code", v.Code, "duration", v.Duration)
	}
}

func (s *Server) observe(ctx context.Context, o Observation) {
	if s.observer == nil {
		return
	}
	defer func() { _ = recover() }()
	o.ServiceID = s.id
	if o.RequestID == "" {
		o.RequestID = domain.RequestID(ctx)
	}
	s.observer.Observe(ctx, o)
}

func (s *Server) observeOperation(ctx context.Context, kind string, op Operation) {
	var duration time.Duration
	if !op.Finished.IsZero() {
		duration = op.Finished.Sub(op.Created)
	}
	s.observe(ctx, Observation{Kind: kind, ProjectID: op.ProjectID, RunID: op.RunID,
		StepID: op.StepID, OperationID: op.ID, Address: op.Address, State: op.State,
		Code: op.Failure, Duration: duration})
}
