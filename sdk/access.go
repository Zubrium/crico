package sdk

import (
	"context"
	"crypto/tls"
	"net/http"
)

// AccessRequest carries transport evidence to the product. The SDK never
// interprets credentials or grants roles. Headers may contain secrets and must
// not be logged by providers.
type AccessRequest struct {
	DataType                                          string
	FileSHA256, FileField                             string
	FileSize                                          int64
	OutputName                                        string
	Method, ServiceID, ProjectID, Address             string
	RunID, StepID, OperationID, SubscriberID, EventID string
	RecipientServiceID, ResourceKey, IdempotencyKey   string
	Transport, RemoteAddr                             string
	Headers                                           http.Header
	TLS                                               *tls.ConnectionState
	Change                                            Change
}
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
func (s *Server) authorize(r *http.Request, method string, p params) (context.Context, string) {
	transport := "unix"
	if r.TLS != nil {
		transport = "https"
	}
	req := AccessRequest{Method: method, ServiceID: s.id, ProjectID: p.ProjectID, Address: p.Address, RunID: p.RunID, StepID: p.StepID, OperationID: p.OperationID, SubscriberID: p.SubscriberID, EventID: p.EventID, RecipientServiceID: p.RecipientServiceID, ResourceKey: p.ResourceKey, IdempotencyKey: p.Key, OutputName: p.Name, Transport: transport, RemoteAddr: r.RemoteAddr, Headers: r.Header.Clone(), TLS: r.TLS, Change: p.Change}
	req.FileSHA256, req.FileSize, req.FileField = p.FileSHA256, p.FileSize, p.FileField
	req.DataType = p.Type
	decision, err := s.access.Check(r.Context(), req)
	if err != nil {
		return nil, "ACCESS_CHECK_FAILED"
	}
	if !decision.Allowed {
		return nil, "ACCESS_DENIED"
	}
	ctx := context.WithValue(r.Context(), accessRequestKey{}, req)
	if decision.Subject != nil {
		ctx = context.WithValue(ctx, subjectKey{}, decision.Subject)
	}
	return ctx, ""
}
