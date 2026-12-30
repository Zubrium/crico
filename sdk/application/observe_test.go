package sdk

import (
	"bytes"
	"context"
	"github.com/Zubrium/crico/sdk/domain"
	"github.com/Zubrium/crico/sdk/presentation"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestObservationsAreSafeAndCorrelated(t *testing.T) {
	ctx := context.Background()
	var records []Observation
	denied := server(t, false)
	denied.observer = ObserverFunc(func(_ context.Context, o Observation) { records = append(records, o) })
	call(denied, `{"jsonrpc":"2.0","id":"request-1","method":"discovery","params":{"api_versions":["1"]}}`)
	require.Len(t, records, 1)
	require.NotEmpty(t, records[0].RequestID)
	require.NotEqual(t, "request-1", records[0].RequestID)
	require.Equal(t, "discovery", records[0].Method)
	require.Equal(t, "failed", records[0].State)
	require.Equal(t, "ACCESS_CHECK_FAILED", records[0].Code)

	events := make(chan Observation, 4)
	s := server(t, true)
	s.observer = ObserverFunc(func(_ context.Context, o Observation) { events <- o })
	request := domain.WithRequestID(ctx, "request-2")
	first, err := s.apply(request, "changes.apply", createParams())
	require.NoError(t, err)
	_, err = s.apply(request, "changes.apply", createParams())
	require.NoError(t, err)
	require.NoError(t, s.Close(ctx))
	accepted, completed := <-events, <-events
	require.Equal(t, "operation.accepted", accepted.Kind)
	require.Equal(t, "operation.completed", completed.Kind)
	require.Equal(t, first.(Operation).ID, accepted.OperationID)
	require.Equal(t, accepted.OperationID, completed.OperationID)
	require.Equal(t, "request-2", completed.RequestID)
	require.Equal(t, "succeeded", completed.State)
	require.Empty(t, events)

	var log bytes.Buffer
	SlogObserver{Logger: slog.New(slog.NewJSONHandler(&log, nil))}.Observe(ctx, completed)
	require.Contains(t, log.String(), completed.OperationID)
	SlogObserver{}.Observe(ctx, completed)
	s.observer = ObserverFunc(func(context.Context, Observation) { panic("exporter failed") })
	require.NotPanics(t, func() { s.observe(ctx, Observation{}) })
}

func TestHTTPMiddlewareRejectionIsObserved(t *testing.T) {
	s := server(t, true)
	var records []Observation
	s.observer = ObserverFunc(func(_ context.Context, o Observation) { records = append(records, o) })
	server, err := presentation.NewServer(s, func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "private reason", http.StatusForbidden) })
	})
	require.NoError(t, err)
	handler := server.Handler()
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/rpc", nil))
	require.Len(t, records, 1)
	require.Equal(t, "http", records[0].Kind)
	require.Equal(t, "rejected", records[0].State)
	require.NotContains(t, records[0].Code, "private reason")
}
