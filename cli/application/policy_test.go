package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	config "github.com/Zubrium/crico/cli/domain"
	"github.com/stretchr/testify/require"
)

type policyFunc func(context.Context, PolicyInput) (Decision, error)

func (f policyFunc) Evaluate(ctx context.Context, p PolicyInput) (Decision, error) { return f(ctx, p) }

func TestPolicyAndApprovalBoundaries(t *testing.T) {
	ctx := context.Background()
	one := 1
	r := Report{Project: "shop", PriorDeletions: 1, Steps: []Step{{Address: "bucket.a", Change: "replace"}, {Address: "bucket.b", Change: "delete"}}}
	c := config.Config{Policies: []config.Policy{
		{Name: "safe", PreventDestroy: true}, {Name: "limit", MaxDeletions: &one}, {Name: "approval", RequireApproval: true}, {Name: "allow"},
	}}
	e := Engine{Adapters: testAdapters(), Policies: []Policy{policyFunc(func(_ context.Context, in PolicyInput) (Decision, error) {
		require.Equal(t, 1, in.PriorDeletions)
		require.Len(t, in.Steps, 2)
		return Decision{ID: "custom", Version: "2", Effect: "allow"}, nil
	})}}
	require.NoError(t, e.evaluatePolicies(ctx, c, &r))
	require.Len(t, r.Policies, 5)
	require.Error(t, approve(r, Approvals{Apply: true, Replacements: []string{"bucket.a"}, Policies: []string{"approval"}}))
	require.Error(t, approve(Report{Steps: r.Steps}, Approvals{}))
	require.Error(t, approve(Report{Steps: r.Steps}, Approvals{Apply: true}))
	require.NoError(t, approve(Report{Steps: r.Steps, FullDeletion: []string{"storage"},
		Policies: []Decision{{ID: "approval", Effect: "require_approval"}}},
		Approvals{Apply: true, Replacements: []string{"bucket.a"}, FullDeletion: []string{"storage"}, Policies: []string{"approval"}}))
	require.Error(t, approve(Report{FullDeletion: []string{"storage"}}, Approvals{Apply: true}))
	require.Error(t, approve(Report{Policies: []Decision{{ID: "bad", Effect: "other"}}}, Approvals{Apply: true}))
	require.Error(t, (Engine{Adapters: testAdapters(), Policies: []Policy{policyFunc(func(context.Context, PolicyInput) (Decision, error) { return Decision{}, errors.New("offline") })}}).evaluatePolicies(ctx, config.Config{}, &Report{}))
	require.Error(t, (Engine{Adapters: testAdapters()}).evaluatePolicies(ctx, config.Config{Policies: []config.Policy{{Name: "x"}, {Name: "x"}}}, &Report{}))
}

func TestLocalFormattingAndInit(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	e := Engine{Adapters: testAdapters(), Dir: dir}
	_, err := e.Init(ctx, "shop")
	require.NoError(t, err)
	ignore := filepath.Join(dir, ".gitignore")
	b, err := os.ReadFile(ignore)
	require.NoError(t, err)
	require.Contains(t, string(b), ".crico/")
	_, err = e.Init(ctx, "shop")
	require.NoError(t, err)
	b2, err := os.ReadFile(ignore)
	require.NoError(t, err)
	require.Equal(t, b, b2)
	path := filepath.Join(dir, "main.hcl")
	require.NoError(t, os.WriteFile(path, []byte("project    \"shop\"   {}\n"), 0600))
	check, err := e.Format(ctx, true)
	require.NoError(t, err)
	require.Equal(t, []string{"main.hcl"}, check.Changed)
	result, err := e.Format(ctx, false)
	require.NoError(t, err)
	require.Equal(t, check.Changed, result.Changed)
	check, err = e.Format(ctx, true)
	require.NoError(t, err)
	require.Empty(t, check.Changed)
	require.NoError(t, os.Symlink(path, filepath.Join(dir, "link.hcl")))
	_, err = e.Format(ctx, true)
	require.Error(t, err)
	_, err = e.Init(ctx, "bad name")
	require.Error(t, err)
}
