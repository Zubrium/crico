package sdk

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

// Observation contains only safe identifiers and outcome codes. Credentials,
// request bodies and product error messages are deliberately excluded.
type Observation struct {
	Kind, RequestID, Method, ServiceID, ProjectID    string
	RunID, StepID, OperationID, Address, State, Code string
	Duration                                         time.Duration
}

// Observer can export audit records, metrics or traces. Implementations should
// return promptly and must not log credentials.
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

type requestIDKey struct{}
type httpObservationKey struct{}

func markHTTPHandled(ctx context.Context) {
	if handled, ok := ctx.Value(httpObservationKey{}).(*bool); ok {
		*handled = true
	}
}

func (s *Server) observeHTTP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		requestID := id()
		w.Header().Set("X-Crico-Request-ID", requestID)
		ctx := context.WithValue(r.Context(), requestIDKey{}, requestID)
		handled := false
		next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, httpObservationKey{}, &handled)))
		if !handled {
			s.observe(ctx, Observation{Kind: "http", State: "rejected", Code: "HTTP_REQUEST_REJECTED", Duration: time.Since(start)})
		}
	})
}

func (s *Server) observe(ctx context.Context, o Observation) {
	if s.observer == nil {
		return
	}
	defer func() { _ = recover() }()
	o.ServiceID = s.id
	if o.RequestID == "" {
		o.RequestID, _ = ctx.Value(requestIDKey{}).(string)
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
