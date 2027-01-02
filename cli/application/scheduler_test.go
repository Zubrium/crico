package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSchedulerLimitsAndIndependentFailure(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "crico-s-")
	require.NoError(t, err)
	t.Cleanup(func() { os.RemoveAll(dir) })
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.hcl"), []byte(`project "shop" {}
service "a" { schema_version = "1" }
service "alias" { schema_version = "1" }
`), 0600))
	socket := filepath.Join(dir, "s.sock")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "crico.yaml"), []byte("services: {a: {socket: s.sock}, alias: {socket: s.sock}}"), 0600))
	l, err := net.Listen("unix", socket)
	require.NoError(t, err)
	var mu sync.Mutex
	var overlap sync.Once
	bothStarted := make(chan struct{})
	active, peak := 0, 0
	var applied []string
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string
			Params map[string]any
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		address, _ := req.Params["address"].(string)
		reply := map[string]any{"jsonrpc": "2.0", "id": "1"}
		switch req.Method {
		case "changes.plan":
			reply["result"] = map[string]any{"change": "create", "expected_revision": nil, "resource_key": ""}
		case "changes.apply":
			mu.Lock()
			active++
			if active > peak {
				peak = active
			}
			applied = append(applied, address)
			if active == 2 {
				overlap.Do(func() { close(bothStarted) })
			}
			mu.Unlock()
			select {
			case <-bothStarted:
			case <-time.After(2 * time.Second):
			}
			mu.Lock()
			active--
			mu.Unlock()
			if address == "bucket.bad" {
				reply["error"] = map[string]any{"code": -32004, "message": "REVISION_CONFLICT", "data": map[string]any{"code": "REVISION_CONFLICT"}}
			} else {
				reply["result"] = map[string]any{"operation_id": address, "state": "succeeded", "result": map[string]any{"resource_key": address}}
			}
		default:
			t.Errorf("unexpected method %s", req.Method)
		}
		_ = json.NewEncoder(w).Encode(reply)
	})}
	go srv.Serve(l)
	defer srv.Close()
	schema := Schema{ID: "same", MaxParallelism: 2, Capabilities: map[string]bool{"apply": true}}
	steps := []Step{
		{Service: "a", Address: "bucket.bad", Change: "create"},
		{Service: "alias", Address: "bucket.good", Change: "create"},
		{Service: "a", Address: "bucket.other", Change: "create"},
		{Service: "a", Address: "bucket.child", Change: "create", WaitFor: []string{"bucket.bad"}},
	}
	j := journal{RunID: "test", Plan: Report{Project: "shop", Schemas: map[string]Schema{"a": schema, "alias": schema}, Steps: steps}, States: []string{"pending", "pending", "pending", "pending"}}
	path := filepath.Join(dir, "journal.json")
	out, err := (Engine{Adapters: testAdapters(), Dir: dir, MaxParallelism: 3}).execute(context.Background(), path, j)
	require.Error(t, err)
	require.Equal(t, []string{"failed", "succeeded", "succeeded", "blocked"}, out.States)
	require.Equal(t, "REVISION_CONFLICT", out.Steps[0].Failure)
	require.Equal(t, []string{"bucket.bad"}, out.Steps[3].BlockedBy)
	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, 2, peak)
	require.Len(t, applied, 3)
	require.NotContains(t, applied, fmt.Sprint("bucket.child"))
}

func TestRejectInconsistentJournalBeforeDiscovery(t *testing.T) {
	e := Engine{Adapters: testAdapters(), Dir: t.TempDir()}
	ctx := context.Background()
	id, err := runID()
	require.NoError(t, err)
	path, err := e.journalPath(id)
	require.NoError(t, err)
	for _, j := range []journal{
		{Version: "1", RunID: id, Wave: 1, Next: &Report{}},
		{Version: "1", RunID: id, Plan: Report{Steps: []Step{{Change: "create"}}}, Next: &Report{}},
	} {
		require.NoError(t, e.writeJournal(path, j))
		_, err = e.Status(ctx, id)
		require.ErrorContains(t, err, "invalid journal")
		_, err = e.Resume(ctx, id, Approvals{Apply: true})
		require.ErrorContains(t, err, "invalid journal")
		_, err = e.RollbackPlan(ctx, id)
		require.ErrorContains(t, err, "invalid journal")
		_, err = e.Continue(ctx, id, Report{}, Approvals{Apply: true})
		require.ErrorContains(t, err, "no pending approval")
	}
}
