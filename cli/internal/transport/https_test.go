package transport

import (
	"bytes"
	"context"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHTTPSAndUpload(t *testing.T) {
	var response = `{"jsonrpc":"2.0","id":"1","result":{"ok":true}}`
	var uploaded string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "Bearer token", r.Header.Get("Authorization"))
		require.Equal(t, "value", r.Header.Get("X-Test"))
		if r.Method == http.MethodPut {
			require.Equal(t, "/files/ticket.signature", r.URL.Path)
			var b bytes.Buffer
			_, err := b.ReadFrom(r.Body)
			require.NoError(t, err)
			uploaded = b.String()
			w.WriteHeader(http.StatusNoContent)
			return
		}
		require.Equal(t, "/rpc", r.URL.Path)
		_, _ = w.Write([]byte(response))
	}))
	defer server.Close()
	ca := filepath.Join(t.TempDir(), "ca.pem")
	require.NoError(t, os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600))
	ep := Endpoint{URL: server.URL, CAFile: ca, Token: "token", Headers: http.Header{"X-Test": []string{"value"}}}
	var result map[string]any
	require.NoError(t, CallEndpoint(context.Background(), ep, "test", map[string]any{}, &result))
	require.Equal(t, true, result["ok"])
	require.NoError(t, Upload(context.Background(), ep, "/files/ticket.signature", strings.NewReader("content"), 7))
	require.Equal(t, "content", uploaded)
	for _, bad := range []string{"http://example.test", "https://user@example.test", "https://example.test/path", "https://example.test/?x=1"} {
		require.Error(t, CallEndpoint(context.Background(), Endpoint{URL: bad}, "test", nil, &result))
	}
	require.Error(t, CallEndpoint(context.Background(), Endpoint{URL: server.URL, ClientCertFile: "missing"}, "test", nil, &result))
	require.Error(t, CallEndpoint(context.Background(), Endpoint{URL: server.URL, CAFile: "missing"}, "test", nil, &result))
	require.Error(t, Upload(context.Background(), ep, "/files/../rpc", strings.NewReader(""), 0))
	response = `{"jsonrpc":"2.0","id":"1","error":{"data":{"code":"ACCESS_DENIED"}}}`
	err := CallEndpoint(context.Background(), ep, "test", nil, &result)
	var rpc *RPCError
	require.True(t, errors.As(err, &rpc))
	require.Equal(t, "RPC: ACCESS_DENIED", rpc.Error())
	for _, bad := range []string{
		`{"jsonrpc":"2.0","id":"1","result":{},"error":{"data":{"code":"X"}}}`,
		`{"jsonrpc":"2.0","id":"1","result":null}`,
		`{"jsonrpc":"2.0","id":"2","result":{}}`,
		strings.Repeat("x", 1<<20+1),
	} {
		response = bad
		require.Error(t, CallEndpoint(context.Background(), ep, "test", nil, &result))
	}
}
