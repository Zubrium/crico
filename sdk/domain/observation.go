package domain

import (
	"context"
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

type requestIDKey struct{}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}
func RequestID(ctx context.Context) string { id, _ := ctx.Value(requestIDKey{}).(string); return id }
