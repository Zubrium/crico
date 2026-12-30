package sdk

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Zubrium/crico/sdk/domain/schema"
	"github.com/Zubrium/crico/sdk/infrastructure"
	"github.com/stretchr/testify/require"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type gate bool

func (g gate) Check(context.Context, AccessRequest) (AccessDecision, error) {
	if !g {
		return AccessDecision{}, errors.New("private reason")
	}
	return AccessDecision{Allowed: true}, nil
}
func server(t testing.TB, allowed bool) *Server {
	t.Helper()
	r := new(Registry)
	fields := schema.Fields{"name": schema.String().Required(), "public": schema.Bool()}
	resource := schema.Resource{Type: "bucket", Fields: fields}
	h := Handlers{Create: func(_ context.Context, m Mutation) (MutationResult, error) {
		return MutationResult{Fields: m.Desired}, nil
	}, Plan: func(_ context.Context, p PlanRequest) (Change, error) {
		if !allowed {
			panic("denied handler")
		}
		if p.Fields["name"] == "" {
			return "", errors.New("private reason")
		}
		return Create, nil
	}}
	require.Error(t, r.RegisterResource(resource, Handlers{}))
	require.Error(t, r.RegisterResource(schema.Resource{Type: "invalid", Fields: schema.Fields{"service": schema.String()}}, h))
	require.NoError(t, r.RegisterResource(resource, h))
	require.Error(t, r.RegisterResource(resource, h))
	delete(fields, "name")
	s, err := NewServer(Config{ServiceID: "storage-01", SchemaVersion: "1", Registry: r, Access: gate(allowed), Store: &infrastructure.MemoryStore{}, StatusTTL: time.Hour, KeyTTL: time.Hour})
	require.NoError(t, err)
	return s
}
func call(s *Server, body string) string {
	w := httptest.NewRecorder()
	testHTTP(s).Handler().ServeHTTP(w, httptest.NewRequest("POST", "/rpc", strings.NewReader(body)))
	return w.Body.String()
}
func TestRPC(t *testing.T) {
	_, err := NewServer(Config{})
	require.Error(t, err)
	s := server(t, true)
	data, err := os.ReadFile("../../contracts/v1/examples/plan.request.json")
	require.NoError(t, err)
	body := string(data)
	require.Contains(t, call(s, body), `"change":"create"`)
	denied := call(server(t, false), body)
	require.Contains(t, denied, "ACCESS_CHECK_FAILED")
	require.NotContains(t, denied, "private reason")
	for _, tc := range []struct{ body, want string }{
		{body + "{}", "INVALID_REQUEST"},
		{strings.Replace(body, "storage-01", "other", 1), "SCHEMA_CHANGED"},
		{strings.Replace(body, "shop-assets", "", 1), "PLAN_FAILED"},
		{strings.Replace(body, "bucket.assets", "other.x", 1), "INVALID_PARAMS"},
		{strings.Replace(body, "changes.plan", "other", 1), "METHOD_NOT_FOUND"},
		{`{"jsonrpc":"2.0","id":"1","method":"discovery","params":{"api_versions":["1"]}}`, "bucket"},
		{`{"jsonrpc":"2.0","id":"2","method":"discovery","params":{}}`, "INCOMPATIBLE_RPC"},
	} {
		require.Contains(t, call(s, tc.body), tc.want)
	}
}
func TestLifecycle(t *testing.T) {
	s := server(t, true)
	l, err := net.Listen("unix", filepath.Join(t.TempDir(), "s"))
	require.NoError(t, err)
	httpServer := testHTTP(s)
	done := make(chan error, 1)
	go func() { done <- httpServer.Serve(l) }()
	require.NoError(t, httpServer.Stop(context.Background()))
	require.NoError(t, <-done)
}
func FuzzRequest(f *testing.F) {
	s := server(f, true)
	f.Add("{}")
	f.Add(`{"jsonrpc":"2.0","id":"x","method":"discovery"}`)
	f.Fuzz(func(t *testing.T, body string) {
		if !json.Valid([]byte(call(s, body))) {
			t.Fatal("invalid reply")
		}
	})
}
