package sdk

import (
	"context"
	"encoding/json"
	"github.com/Zubrium/crico/sdk/infrastructure"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Zubrium/crico/sdk/domain/schema"
	"github.com/stretchr/testify/require"
)

type accessFunc func(context.Context, AccessRequest) (AccessDecision, error)

func (f accessFunc) Check(ctx context.Context, r AccessRequest) (AccessDecision, error) {
	return f(ctx, r)
}
func TestProductAuthorizesAndReceivesSubject(t *testing.T) {
	s := server(t, true)
	s.access = accessFunc(func(_ context.Context, r AccessRequest) (AccessDecision, error) {
		require.Equal(t, "Bearer example", r.Headers.Get("Authorization"))
		require.Equal(t, "unix", r.Transport)
		return AccessDecision{Allowed: true, Subject: "operator"}, nil
	})
	s.rpcMiddleware = []RPCMiddleware{func(ctx context.Context, info RPCInfo, next RPCNext) (any, error) {
		require.Equal(t, "operator", Subject(ctx))
		return next(ctx)
	}}
	req := httptest.NewRequest(http.MethodPost, "/rpc", strings.NewReader(`{"jsonrpc":"2.0","id":"1","method":"discovery","params":{"api_versions":["1"]}}`))
	req.Header.Set("Authorization", "Bearer example")
	w := httptest.NewRecorder()
	testHTTP(s).Handler().ServeHTTP(w, req)
	require.Contains(t, w.Body.String(), "storage-01")
	s.access = accessFunc(func(context.Context, AccessRequest) (AccessDecision, error) { return AccessDecision{}, nil })
	w = httptest.NewRecorder()
	testHTTP(s).Handler().ServeHTTP(w, req)
	// Request bodies are consumed; a fresh request tests explicit denial.
	req = httptest.NewRequest(http.MethodPost, "/rpc", strings.NewReader(`{"jsonrpc":"2.0","id":"1","method":"discovery","params":{"api_versions":["1"]}}`))
	w = httptest.NewRecorder()
	testHTTP(s).Handler().ServeHTTP(w, req)
	require.Contains(t, w.Body.String(), "ACCESS_DENIED")
}
func TestAdoptAndSensitiveOutput(t *testing.T) {
	ctx := context.Background()
	var reg Registry
	require.NoError(t, reg.RegisterResource(schema.Resource{Type: "bucket", Fields: schema.Fields{"name": schema.String().Required()}, Outputs: schema.Fields{"token": schema.String().Sensitive()}}, Handlers{
		Plan: func(context.Context, PlanRequest) (Change, error) { return Create, nil },
		Adopt: func(_ context.Context, r AdoptRequest) (AdoptResult, error) {
			if r.ResourceKey != "external" || r.Revision != "v1" {
				return AdoptResult{}, ErrDenied
			}
			return AdoptResult{Fields: map[string]any{"name": "existing"}, Outputs: map[string]any{"token": "private"}}, nil
		},
	}))
	s, err := NewServer(Config{ServiceID: "storage", SchemaVersion: "1", Registry: &reg, Access: gate(true), Store: &infrastructure.MemoryStore{}, StatusTTL: time.Hour, KeyTTL: time.Hour})
	require.NoError(t, err)
	defer s.Close(ctx)
	rev := "v1"
	p := params{ProjectID: "shop", Address: "bucket.assets", ResourceKey: "external", Revision: &rev, RunID: "run", StepID: "step", Key: "adopt"}
	v, err := s.projectCall(ctx, "resources.adopt", p)
	require.NoError(t, err)
	op := waitOperation(t, s, v.(Operation).ID)
	require.Equal(t, "succeeded", op.State)
	data, err := json.Marshal(op)
	require.NoError(t, err)
	require.NotContains(t, string(data), "private")
	q := params{ProjectID: "shop", ResourceKey: "external", Name: "token"}
	_, err = s.projectCall(ctx, "outputs.read", q)
	require.ErrorIs(t, err, ErrDenied)
	q.RecipientServiceID = "web"
	out, err := s.projectCall(ctx, "outputs.read", q)
	require.NoError(t, err)
	require.Equal(t, "private", out.(map[string]any)["value"])
}
