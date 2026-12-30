package integration

import (
	"bytes"
	"context"
	"github.com/Zubrium/crico/sdk/infrastructure"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zubrium/crico/cli/application"
	"github.com/Zubrium/crico/cli/presentation"
	"github.com/Zubrium/crico/sdk/application"
	"github.com/Zubrium/crico/sdk/domain/schema"
	"github.com/stretchr/testify/require"
)

type files struct {
	mu   sync.Mutex
	data map[sdk.Upload][]byte
}

func (s *files) Stage(_ context.Context, ref sdk.Upload, r io.Reader) error {
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[ref] = b
	return nil
}
func (s *files) Open(_ context.Context, ref sdk.Upload) (io.ReadCloser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.data[ref]
	if !ok {
		return nil, os.ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(b)), nil
}

func TestFileUpload(t *testing.T) {
	ctx := context.Background()
	dir, err := os.MkdirTemp("/tmp", "crico-files-")
	require.NoError(t, err)
	t.Cleanup(func() { os.RemoveAll(dir) })
	store := &files{data: map[sdk.Upload][]byte{}}
	var registry sdk.Registry
	var written []byte
	require.NoError(t, registry.RegisterResource(schema.Resource{Type: "artifact", Fields: schema.Fields{
		"payload": schema.File().Required(),
	}}, sdk.Handlers{
		Plan: func(context.Context, sdk.PlanRequest) (sdk.Change, error) { return sdk.Create, nil },
		Create: func(ctx context.Context, m sdk.Mutation) (sdk.MutationResult, error) {
			f, err := store.Open(ctx, m.Files["payload"])
			if err != nil {
				return sdk.MutationResult{}, err
			}
			defer f.Close()
			written, err = io.ReadAll(f)
			return sdk.MutationResult{Fields: m.Desired}, err
		},
	}))
	server, err := newSDKServer(sdk.Config{ServiceID: "artifacts", SchemaVersion: "1", Registry: &registry,
		Access: access{}, Store: &infrastructure.MemoryStore{}, StatusTTL: time.Hour, KeyTTL: time.Hour,
		Files: store, UploadKey: []byte(strings.Repeat("u", 32))})
	require.NoError(t, err)
	l, err := net.Listen("unix", filepath.Join(dir, "service.sock"))
	require.NoError(t, err)
	go server.Serve(l)
	t.Cleanup(func() { require.NoError(t, server.Stop(ctx)) })
	require.NoError(t, os.WriteFile(filepath.Join(dir, "crico.yaml"), []byte("services: {storage: {socket: service.sock}}\n"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.hcl"), []byte(`project "shop" {}
service "storage" { schema_version = "1" }
resource "artifact" "app" {
  service = "storage"
  payload = file("payload.bin")
}
`), 0600))
	path := filepath.Join(dir, "payload.bin")
	require.NoError(t, os.WriteFile(path, []byte("original content"), 0600))
	e := cli.Engine{Adapters: presentation.DefaultAdapters(), Dir: dir}
	_, err = e.Manifest(ctx, true)
	require.NoError(t, err)
	plan, err := e.Plan(ctx)
	require.NoError(t, err)
	require.Len(t, plan.Steps[0].Files, 1)
	require.Empty(t, store.data)
	require.NoError(t, os.WriteFile(path, []byte("changed content"), 0600))
	_, err = e.Apply(ctx, plan, cli.Approvals{Apply: true})
	require.Error(t, err)
	require.Empty(t, store.data)
	require.NoError(t, os.WriteFile(path, []byte("original content"), 0600))
	run, err := e.Apply(ctx, plan, cli.Approvals{Apply: true})
	require.NoError(t, err)
	require.Equal(t, []string{"succeeded"}, run.States)
	require.Equal(t, "original content", string(written))
	require.Len(t, store.data, 1)
}
