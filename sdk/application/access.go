package sdk

import (
	"context"
	"github.com/Zubrium/crico/sdk/domain"
)

type AccessRequest = domain.AccessRequest

type AccessDecision struct {
	Allowed bool
	Subject any
}
type AccessProvider interface {
	Check(context.Context, AccessRequest) (AccessDecision, error)
}
type subjectKey struct{}
type accessRequestKey struct{}

// Subject returns the opaque principal supplied by the product's access provider.
func Subject(ctx context.Context) any { return ctx.Value(subjectKey{}) }
func (s *Server) authorize(ctx context.Context, evidence AccessRequest, method string, p params) (context.Context, string) {
	req := evidence
	req.Method, req.ServiceID, req.ProjectID, req.Address = method, s.id, p.ProjectID, p.Address
	req.RunID, req.StepID, req.OperationID, req.SubscriberID, req.EventID = p.RunID, p.StepID, p.OperationID, p.SubscriberID, p.EventID
	req.RecipientServiceID, req.ResourceKey, req.IdempotencyKey, req.OutputName, req.Change = p.RecipientServiceID, p.ResourceKey, p.Key, p.Name, p.Change
	req.FileSHA256, req.FileSize, req.FileField = p.FileSHA256, p.FileSize, p.FileField
	req.DataType = p.Type
	decision, err := s.access.Check(ctx, req)
	if err != nil {
		return nil, "ACCESS_CHECK_FAILED"
	}
	if !decision.Allowed {
		return nil, "ACCESS_DENIED"
	}
	ctx = context.WithValue(ctx, accessRequestKey{}, req)
	if decision.Subject != nil {
		ctx = context.WithValue(ctx, subjectKey{}, decision.Subject)
	}
	return ctx, ""
}
