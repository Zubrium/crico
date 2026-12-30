package sdk

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Zubrium/crico/sdk/schema"
	"github.com/stretchr/testify/require"
)

type testFiles struct{ staged int }

func (s *testFiles) Stage(_ context.Context, _ Upload, r io.Reader) error {
	_, err := io.Copy(io.Discard, r)
	s.staged++
	return err
}
func (*testFiles) Open(context.Context, Upload) (io.ReadCloser, error) { return nil, ErrConflict }

type uploadGate struct {
	allowed bool
	last    AccessRequest
}

func (g *uploadGate) Check(_ context.Context, r AccessRequest) (AccessDecision, error) {
	g.last = r
	return AccessDecision{Allowed: g.allowed}, nil
}

type unreadable struct{ reads int }

func (r *unreadable) Read([]byte) (int, error) { r.reads++; return 0, io.EOF }

func TestUploadAuthorizationAndDigest(t *testing.T) {
	var reg Registry
	require.NoError(t, reg.RegisterResource(schema.Resource{Type: "artifact", Fields: schema.Fields{"payload": schema.File().Required()}}, Handlers{
		Plan:   func(context.Context, PlanRequest) (Change, error) { return Create, nil },
		Create: func(context.Context, Mutation) (MutationResult, error) { return MutationResult{}, nil },
	}))
	gate := &uploadGate{allowed: true}
	store := &testFiles{}
	s, err := NewServer(Config{ServiceID: "storage", SchemaVersion: "1", Registry: &reg, Access: gate, Store: &MemoryStore{},
		StatusTTL: time.Hour, KeyTTL: time.Hour, Files: store, UploadKey: []byte(strings.Repeat("x", 32))})
	require.NoError(t, err)
	defer s.Stop(context.Background())
	data := []byte("verified")
	p := params{ProjectID: "shop", Address: "artifact.web", RunID: "run", StepID: "0", Key: "key",
		Inputs: map[string]any{"payload": map[string]any{"sha256": fmt.Sprintf("%x", sha256.Sum256(data)), "size": len(data)}}}
	v, err := s.projectCall(context.Background(), "changes.prepare", p)
	require.NoError(t, err)
	path := v.(map[string]any)["tickets"].(map[string]string)["payload"]
	call := func(body io.Reader) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPut, path, body)
		w := httptest.NewRecorder()
		s.http.Handler.ServeHTTP(w, r)
		return w
	}
	gate.allowed = false
	reader := &unreadable{}
	require.Equal(t, http.StatusForbidden, call(reader).Code)
	require.Zero(t, reader.reads)
	require.Equal(t, "files.upload", gate.last.Method)
	require.Equal(t, "payload", gate.last.FileField)
	gate.allowed = true
	require.Equal(t, http.StatusBadRequest, call(bytes.NewReader([]byte("tampered"))).Code)
	require.Zero(t, store.staged)
	require.Equal(t, http.StatusNoContent, call(bytes.NewReader(data)).Code)
	require.Equal(t, 1, store.staged)
	w := httptest.NewRecorder()
	s.http.Handler.ServeHTTP(w, httptest.NewRequest(http.MethodPut, path+"x", bytes.NewReader(data)))
	require.Equal(t, http.StatusForbidden, w.Code)
}
