package cli

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInventoryRequiresExplicitEnd(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "crico-page-")
	require.NoError(t, err)
	defer os.RemoveAll(dir)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.hcl"), []byte("project \"shop\" {}\nservice \"a\" { schema_version = \"1\" }\n"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "crico.yaml"), []byte("services: {a: {socket: s.sock}}"), 0600))
	e := Engine{Adapters: testAdapters(), Dir: dir}
	c, err := e.load()
	require.NoError(t, err)
	for _, tc := range []struct {
		name, reply string
		valid       bool
	}{
		{"missing", `{"items":[]}`, false},
		{"empty", `{"items":[],"next_cursor":""}`, false},
		{"repeated", `{"items":[],"next_cursor":"loop"}`, false},
		{"end", `{"items":[],"next_cursor":null}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l, err := net.Listen("unix", filepath.Join(dir, "s.sock"))
			require.NoError(t, err)
			srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte(`{"jsonrpc":"2.0","id":"1","result":` + tc.reply + "}"))
			})}
			go srv.Serve(l)
			defer srv.Close()
			items, err := e.inventory(context.Background(), c, "a", Schema{ID: "storage", Version: "1"}, "shop")
			if tc.valid {
				require.NoError(t, err)
				require.Empty(t, items)
			} else {
				require.Error(t, err)
				require.Nil(t, items)
			}
		})
	}
}
