package transport

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRPCFixturePairs(t *testing.T) {
	files, err := filepath.Glob("../../../contracts/v1/examples/*.request.json")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	dir, err := os.MkdirTemp("/tmp", "crico-rpc-")
	require.NoError(t, err)
	defer os.RemoveAll(dir)
	socket := filepath.Join(dir, "rpc")
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			body, err := os.ReadFile(file)
			require.NoError(t, err)
			var req struct {
				Method string
				Params json.RawMessage
			}
			require.NoError(t, json.Unmarshal(body, &req))
			reply, err := os.ReadFile(strings.TrimSuffix(file, ".request.json") + ".response.json")
			require.NoError(t, err)
			var response struct{ Result json.RawMessage }
			require.NoError(t, json.Unmarshal(reply, &response))
			l, err := net.Listen("unix", socket)
			require.NoError(t, err)
			srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var raw json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
					t.Error(err)
					return
				}
				w.Write(reply)
			})}
			go srv.Serve(l)
			defer srv.Close()
			var result json.RawMessage
			require.NoError(t, Call(context.Background(), socket, req.Method, req.Params, &result))
			require.JSONEq(t, string(response.Result), string(result))
		})
	}
}
