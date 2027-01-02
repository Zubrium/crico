// Package testservice provides a Unix RPC fixture for client tests.
package testservice

import (
	"embed"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

//go:embed testdata/*
var fixtures embed.FS

func Start(t *testing.T, _ string) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "crico-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	for _, name := range []string{"main.hcl", "crico.yaml"} {
		b, err := fixtures.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := fixtures.ReadFile("testdata/plan.response.json")
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("unix", filepath.Join(dir, "crico.sock"))
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Method string }
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
			return
		}
		switch q.Method {
		case "discovery":
			w.Write([]byte(`{"jsonrpc":"2.0","id":"1","result":{"api_version":"1","service_id":"storage-01","schema_version":"1","max_parallelism":1,"resources":{"bucket":{"type":"bucket","fields":{"name":{"type":"string","required":true},"public":{"type":"bool","required":false}}}}}}`))
		case "changes.plan":
			w.Write(plan)
		default:
			t.Errorf("unexpected RPC %s", q.Method)
		}
	})}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	return dir
}
