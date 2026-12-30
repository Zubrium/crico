package transport

import (
	"context"
	"github.com/stretchr/testify/require"
	"net"
	"net/http"
	"path/filepath"
	"testing"
)

func TestCall(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s")
	l, err := net.Listen("unix", path)
	require.NoError(t, err)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"jsonrpc":"2.0","id":"other","result":{}}`))
	})}
	go srv.Serve(l)
	defer srv.Close()
	require.Error(t, Call(context.Background(), path, "x", nil, new(any)))
	require.Error(t, Call(context.Background(), path, "x", make(chan int), new(any)))
	require.Error(t, Call(context.Background(), path+"oops", "x", nil, new(any)))
}
