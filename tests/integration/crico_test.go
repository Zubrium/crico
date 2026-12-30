package integration

import (
	"context"
	"encoding/json"
	"github.com/Zubrium/crico/sdk/infrastructure"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Zubrium/crico/cli/application"
	"github.com/Zubrium/crico/cli/presentation"
	"github.com/Zubrium/crico/sdk/application"
	"github.com/Zubrium/crico/sdk/domain/schema"
	"github.com/stretchr/testify/require"
)

type access struct{}

func (access) Check(context.Context, sdk.AccessRequest) (sdk.AccessDecision, error) {
	return sdk.AccessDecision{Allowed: true}, nil
}

type recipientAccess struct{ allow *atomic.Bool }

func (a recipientAccess) Check(_ context.Context, r sdk.AccessRequest) (sdk.AccessDecision, error) {
	if r.Method == "outputs.read" && r.OutputName == "token" {
		return sdk.AccessDecision{Allowed: a.allow.Load() && r.RecipientServiceID == "accounts-01"}, nil
	}
	return sdk.AccessDecision{Allowed: true}, nil
}

func TestAuthorizedSensitiveTransfer(t *testing.T) {
	t.Run("direct", func(t *testing.T) { checkSensitiveTransfer(t, false) })
	t.Run("function", func(t *testing.T) { checkSensitiveTransfer(t, true) })
}
func checkSensitiveTransfer(t *testing.T, useFunction bool) {
	ctx := context.Background()
	dir, err := os.MkdirTemp("/tmp", "crico-transfer-")
	require.NoError(t, err)
	t.Cleanup(func() { os.RemoveAll(dir) })
	var allow atomic.Bool
	allow.Store(true)
	var issuer sdk.Registry
	require.NoError(t, issuer.RegisterResource(schema.Resource{Type: "issuer", Fields: schema.Fields{
		"name": schema.String().Required(),
	}, Outputs: schema.Fields{"token": schema.String().Sensitive().Required()}}, sdk.Handlers{
		Plan: func(_ context.Context, r sdk.PlanRequest) (sdk.Change, error) { return sdk.Create, nil },
		Create: func(_ context.Context, m sdk.Mutation) (sdk.MutationResult, error) {
			return sdk.MutationResult{Fields: m.Desired, Outputs: map[string]any{"token": "private-issued-token"}}, nil
		},
	}))
	var receiver sdk.Registry
	var calls atomic.Int32
	if useFunction {
		require.NoError(t, receiver.RegisterFunction(schema.Function{Name: "normalize", Parameters: []schema.Parameter{{Name: "token", Field: schema.String().Sensitive()}, {Name: "label", Field: schema.String()}}, Result: schema.String().Sensitive()}, func(_ context.Context, args []any) (any, error) {
			calls.Add(1)
			return args[0].(string) + args[1].(string), nil
		}))
	}
	var written atomic.Int32
	require.NoError(t, receiver.RegisterResource(schema.Resource{Type: "account", Fields: schema.Fields{
		"password": schema.String().Sensitive().Required(),
	}}, sdk.Handlers{
		Plan: func(context.Context, sdk.PlanRequest) (sdk.Change, error) { return sdk.Create, nil },
		Read: func(context.Context, sdk.Binding) (sdk.ReadResult, error) { return sdk.ReadResult{}, nil },
		Create: func(_ context.Context, m sdk.Mutation) (sdk.MutationResult, error) {
			expected := "private-issued-token"
			if useFunction {
				expected += "-suffix"
			}
			if m.Desired["password"] != expected {
				return sdk.MutationResult{}, sdk.ErrConflict
			}
			written.Add(1)
			return sdk.MutationResult{Fields: m.Desired}, nil
		},
	}))
	for name, cfg := range map[string]sdk.Config{
		"issuer":   {ServiceID: "issuer-01", Registry: &issuer, Access: recipientAccess{&allow}},
		"accounts": {ServiceID: "accounts-01", Registry: &receiver, Access: access{}, SecretKey: []byte(strings.Repeat("k", 32))},
	} {
		cfg.SchemaVersion, cfg.Store, cfg.StatusTTL, cfg.KeyTTL = "1", &infrastructure.MemoryStore{}, time.Hour, time.Hour
		server, err := newSDKServer(cfg)
		require.NoError(t, err)
		l, err := net.Listen("unix", filepath.Join(dir, name+".sock"))
		require.NoError(t, err)
		go server.Serve(l)
		t.Cleanup(func() { require.NoError(t, server.Stop(ctx)) })
	}
	settings := "services:\n  issuer: {socket: issuer.sock}\n  accounts: {socket: accounts.sock}\nsensitive_transfers:\n  - {from: issuer, to: accounts}\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "crico.yaml"), []byte(settings), 0600))
	hcl := `project "shop" {}
service "issuer" { schema_version = "1" }
service "accounts" { schema_version = "1" }
resource "issuer" "web" {
  service = "issuer"
  name = "web"
}
resource "account" "web" {
  service = "accounts"
  password = resource.issuer.web.outputs.token
}
`
	if useFunction {
		hcl = strings.Replace(hcl, "resource.issuer.web.outputs.token", `accounts::normalize(resource.issuer.web.outputs.token,"-suffix")`, 1)
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.hcl"), []byte(hcl), 0600))
	e := cli.Engine{Adapters: presentation.DefaultAdapters(), Dir: dir}
	_, err = e.Manifest(ctx, true)
	require.NoError(t, err)
	p, err := e.Plan(ctx)
	require.NoError(t, err)
	require.Equal(t, "deferred", p.Steps[1].Change)
	require.Zero(t, calls.Load())
	run, err := e.Apply(ctx, p, cli.Approvals{Apply: true})
	require.NoError(t, err)
	require.True(t, run.AwaitingApproval)
	raw, err := os.ReadFile(run.NextPlan)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "private-issued-token")
	var envelope struct {
		Result cli.Report `json:"result"`
	}
	require.NoError(t, json.Unmarshal(raw, &envelope))
	next := envelope.Result
	previous := calls.Load()
	if useFunction {
		require.Positive(t, previous)
	}
	allow.Store(false)
	_, err = e.Continue(ctx, run.RunID, next, cli.Approvals{Apply: true})
	require.Error(t, err)
	require.Zero(t, written.Load())
	allow.Store(true)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "crico.yaml"), []byte(strings.Split(settings, "sensitive_transfers:")[0]), 0600))
	_, err = e.Continue(ctx, run.RunID, next, cli.Approvals{Apply: true})
	require.Error(t, err)
	require.Zero(t, written.Load())
	require.Equal(t, previous, calls.Load())
	require.NoError(t, os.WriteFile(filepath.Join(dir, "crico.yaml"), []byte(settings), 0600))
	_, err = e.Continue(ctx, run.RunID, next, cli.Approvals{Apply: true})
	require.NoError(t, err)
	require.EqualValues(t, 1, written.Load())
	journal, err := os.ReadFile(filepath.Join(dir, ".crico", "runs", run.RunID, "journal.json"))
	require.NoError(t, err)
	require.NotContains(t, string(journal), "private-issued-token")
}

func TestSecretPlanAndPaginatedInventory(t *testing.T) {
	ctx := context.Background()
	dir, err := os.MkdirTemp("/tmp", "crico-integration-")
	require.NoError(t, err)
	t.Cleanup(func() { os.RemoveAll(dir) })
	var registry sdk.Registry
	var mu sync.Mutex
	objects := map[string]map[string]any{}
	write := func(_ context.Context, m sdk.Mutation) (sdk.MutationResult, error) {
		mu.Lock()
		defer mu.Unlock()
		objects[m.Address] = m.Desired
		return sdk.MutationResult{Fields: m.Desired}, nil
	}
	require.NoError(t, registry.RegisterResource(schema.Resource{Type: "account", Fields: schema.Fields{
		"name": schema.String().Required(), "password": schema.String().Sensitive().Required(),
	}}, sdk.Handlers{
		Plan: func(_ context.Context, r sdk.PlanRequest) (sdk.Change, error) {
			if r.Before == nil {
				return sdk.Create, nil
			}
			return sdk.Update, nil
		},
		Read: func(_ context.Context, b sdk.Binding) (sdk.ReadResult, error) {
			mu.Lock()
			defer mu.Unlock()
			fields, ok := objects[b.Address]
			return sdk.ReadResult{Exists: ok, Fields: fields, Revision: b.Revision}, nil
		},
		Create: write, Update: write,
	}))
	server, err := newSDKServer(sdk.Config{ServiceID: "accounts-01", SchemaVersion: "1", Registry: &registry,
		Access: access{}, Store: &infrastructure.MemoryStore{}, StatusTTL: time.Hour, KeyTTL: time.Hour,
		SecretKey: []byte(strings.Repeat("k", 32)), PageSize: 1})
	require.NoError(t, err)
	listener, err := net.Listen("unix", filepath.Join(dir, "service.sock"))
	require.NoError(t, err)
	go server.Serve(listener)
	t.Cleanup(func() { require.NoError(t, server.Stop(ctx)) })
	require.NoError(t, os.WriteFile(filepath.Join(dir, "crico.yaml"), []byte("services:\n  accounts:\n    socket: service.sock\n"), 0600))
	hcl := `project "shop" {}
service "accounts" { schema_version = "1" }
resource "account" "first" {
  service = "accounts"
  name = "first"
  password = secret("env", "CRICO_TEST_PASSWORD")
}
resource "account" "second" {
  service = "accounts"
  name = "second"
  password = secret("env", "CRICO_TEST_PASSWORD")
}
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.hcl"), []byte(hcl), 0600))
	t.Setenv("CRICO_TEST_PASSWORD", "first-private-value")
	engine := cli.Engine{Adapters: presentation.DefaultAdapters(), Dir: dir}
	_, err = engine.Manifest(ctx, true)
	require.NoError(t, err)
	plan, err := engine.Plan(ctx)
	require.NoError(t, err)
	raw, err := json.Marshal(plan)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "first-private-value")
	require.Len(t, plan.Steps, 2)
	t.Setenv("CRICO_TEST_PASSWORD", "changed-private-value")
	_, err = engine.Apply(ctx, plan, cli.Approvals{Apply: true})
	require.Error(t, err)
	mu.Lock()
	require.Empty(t, objects)
	mu.Unlock()
	t.Setenv("CRICO_TEST_PASSWORD", "first-private-value")
	run, err := engine.Apply(ctx, plan, cli.Approvals{Apply: true})
	require.NoError(t, err)
	require.Equal(t, []string{"succeeded", "succeeded"}, run.States)
	journal, err := os.ReadFile(filepath.Join(dir, ".crico", "runs", run.RunID, "journal.json"))
	require.NoError(t, err)
	require.NotContains(t, string(journal), "first-private-value")
	plan, err = engine.Plan(ctx)
	require.NoError(t, err)
	require.Equal(t, "noop", plan.Steps[0].Change)
	require.Equal(t, "noop", plan.Steps[1].Change)
}
