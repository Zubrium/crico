package cli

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

func TestMigrationPreviewApprovalAndConflict(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "crico-m-")
	require.NoError(t, err)
	defer os.RemoveAll(dir)
	write := func(name, data string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(data), 0600))
	}
	original := `project "shop" {}
service "storage" { schema_version = "1" }
resource "bucket" "assets" {
  service = "storage"
  old_name = "assets" # keep comment
}
`
	write("main.hcl", original)
	write("crico.yaml", "services: {storage: {socket: s.sock}}")
	l, err := net.Listen("unix", filepath.Join(dir, "s.sock"))
	require.NoError(t, err)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Method string }
		_ = json.NewDecoder(r.Body).Decode(&q)
		var result any
		switch q.Method {
		case "discovery":
			result = map[string]any{"api_version": "1", "service_id": "storage", "schema_version": "2", "max_parallelism": 1,
				"resources":    map[string]any{"bucket": map[string]any{"type": "bucket", "fields": map[string]any{"name": map[string]any{"type": "string", "required": true}}}},
				"capabilities": map[string]bool{"plan": true, "apply": true}}
		case "migrations.list":
			result = map[string]any{"migrations": []MigrationRule{{ID: "rename", From: "1", To: "2", Renames: map[string]map[string]string{"bucket": {"old_name": "name"}}}}}
		default:
			t.Errorf("unexpected RPC %s", q.Method)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": "1", "result": result})
	})}
	go srv.Serve(l)
	defer srv.Close()
	e := Engine{Adapters: testAdapters(), Dir: dir}
	ctx := context.Background()
	plan, err := e.MigrationPlan(ctx, "storage", "1", "2")
	require.NoError(t, err)
	require.Len(t, plan.Edits, 2)
	require.Error(t, e.ApplyMigration(ctx, plan, "wrong"))
	write("main.hcl", original+"# changed\n")
	require.Error(t, e.ApplyMigration(ctx, plan, plan.ID))
	write("main.hcl", original)
	require.NoError(t, e.ApplyMigration(ctx, plan, plan.ID))
	b, err := os.ReadFile(filepath.Join(dir, "main.hcl"))
	require.NoError(t, err)
	require.Contains(t, string(b), `schema_version = "2"`)
	require.True(t, strings.Contains(string(b), `name = "assets" # keep comment`))
}
