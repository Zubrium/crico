package sdk

import (
	"context"
	"crypto/tls"
	"github.com/Zubrium/crico/sdk/infrastructure"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Zubrium/crico/sdk/domain/schema"
	"github.com/stretchr/testify/require"
)

func TestRenewalAndMigrationRegistration(t *testing.T) {
	ctx := context.Background()
	store := &infrastructure.MemoryStore{}
	now := time.Unix(100, 0)
	tokens, err := AcquireLeases(ctx, store, []LeaseRequest{{Project: "p", Resource: "a", Owner: "one"}, {Project: "p", Resource: "b", Owner: "one"}}, now, time.Second)
	require.NoError(t, err)
	renewed, err := RenewLeases(ctx, store, tokens, now.Add(time.Millisecond), time.Second)
	require.NoError(t, err)
	require.True(t, renewed[0].Expires.After(tokens[0].Expires))
	_, err = RenewLeases(ctx, store, tokens, now, 0)
	require.Error(t, err)
	_, err = RenewLeases(ctx, store, tokens, now.Add(2*time.Second), time.Second)
	require.ErrorIs(t, err, ErrConflict)
	require.NoError(t, ReleaseLeases(ctx, store, renewed, now))
	var reg Registry
	m := schema.Migration{ID: "rename", From: "1", To: "2", Renames: map[string]map[string]string{"bucket": {"old": "name"}}}
	require.NoError(t, reg.RegisterMigration(m))
	require.Error(t, reg.RegisterMigration(m))
	m.ID, m.From, m.To = "invalid", "2", "3"
	m.Renames["bucket"]["name"] = "name"
	require.Error(t, reg.RegisterMigration(m))
}

func TestTLSListener(t *testing.T) {
	s := server(t, true)
	httpServer := testHTTP(s)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer l.Close()
	require.Error(t, httpServer.ServeTLS(l, nil))
	require.Error(t, httpServer.ServeTLS(l, &tls.Config{MinVersion: tls.VersionTLS10, GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return nil, nil }}))
	fixture := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	cfg := fixture.TLS.Clone()
	client := fixture.Client()
	fixture.Close()
	done := make(chan error, 1)
	go func() { done <- httpServer.ServeTLS(l, cfg) }()
	req, err := http.NewRequest(http.MethodPost, "https://"+l.Addr().String()+"/rpc", strings.NewReader(`{"jsonrpc":"2.0","id":"1","method":"discovery","params":{"api_versions":["1"]}}`))
	require.NoError(t, err)
	res, err := client.Do(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	res.Body.Close()
	require.NoError(t, httpServer.Stop(context.Background()))
	require.NoError(t, <-done)
}

func TestAdoptChecksOwnership(t *testing.T) {
	ctx := context.Background()
	var registry Registry
	require.NoError(t, registry.RegisterResource(schema.Resource{Type: "bucket", Fields: schema.Fields{"name": schema.String().Required()}}, Handlers{
		Plan: func(context.Context, PlanRequest) (Change, error) { return Create, nil },
		Adopt: func(_ context.Context, r AdoptRequest) (AdoptResult, error) {
			if r.ResourceKey != "external" {
				return AdoptResult{}, ErrDenied
			}
			return AdoptResult{Fields: map[string]any{"name": "existing"}}, nil
		},
	}))
	s, err := NewServer(Config{ServiceID: "storage", SchemaVersion: "1", Registry: &registry, Access: gate(true), Store: &infrastructure.MemoryStore{}, StatusTTL: time.Hour, KeyTTL: time.Hour})
	require.NoError(t, err)
	defer s.Close(ctx)
	rev := "7"
	p := params{ProjectID: "shop", Address: "bucket.web", ResourceKey: "external", Revision: &rev}
	p.Desired.Kind = "adopt"
	_, err = s.projectCall(ctx, "changes.plan", p)
	require.NoError(t, err)
	p.RunID, p.StepID, p.Key = "run", "0", "adopt"
	v, err := s.projectCall(ctx, "resources.adopt", p)
	require.NoError(t, err)
	require.Equal(t, "succeeded", waitOperation(t, s, v.(Operation).ID).State)
	_, err = s.projectCall(ctx, "changes.plan", p)
	require.ErrorIs(t, err, ErrConflict)
	p.ProjectID = "other"
	_, err = s.projectCall(ctx, "changes.plan", p)
	require.ErrorIs(t, err, ErrConflict)
}
