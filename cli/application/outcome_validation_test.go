package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"testing"

	"github.com/Zubrium/crico/cli/domain"
)

type outcomeProbe struct {
	submitErr, readErr error
	replies            []operation
	calls              []string
}

func (p *outcomeProbe) Call(_ context.Context, _ domain.Endpoint, method string, _ any, result any) error {
	p.calls = append(p.calls, method)
	if method != "operations.status" {
		return p.submitErr
	}
	if p.readErr != nil {
		return p.readErr
	}
	if len(p.replies) == 0 {
		return errors.New("no status reply")
	}
	reply := p.replies[0]
	p.replies = p.replies[1:]
	raw, err := json.Marshal(reply)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, result)
}
func (*outcomeProbe) Upload(context.Context, domain.Endpoint, string, io.Reader, int64) error {
	return errors.New("unexpected upload")
}

func TestUncertainSubmissionUsesStatusOnly(t *testing.T) {
	for _, tc := range []struct {
		name    string
		err     error
		readErr error
		replies []operation
		calls   []string
		state   string
		wantErr bool
	}{
		{"unknown", &domain.RPCError{Code: "OUTCOME_UNKNOWN"}, nil, []operation{{ID: "op", State: "succeeded"}}, []string{"changes.apply", "operations.status"}, "succeeded", false},
		{"unrecognized", &domain.RPCError{Code: "FUTURE_ERROR"}, nil, []operation{{ID: "op", State: "succeeded"}}, []string{"changes.apply", "operations.status"}, "succeeded", false},
		{"unavailable", errors.New("connection lost"), errors.New("offline"), nil, []string{"changes.apply", "operations.status"}, "", true},
		{"denied", &domain.RPCError{Code: "DENIED"}, nil, nil, []string{"changes.apply"}, "failed", false},
		{"invalid status", errors.New("connection lost"), nil, []operation{{ID: "op", State: "future"}}, []string{"changes.apply", "operations.status"}, "future", true},
		{"identity changed", errors.New("connection lost"), nil, []operation{{ID: "op", State: "running"}, {ID: "other", State: "succeeded"}}, []string{"changes.apply", "operations.status", "operations.status"}, "running", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probe := &outcomeProbe{submitErr: tc.err, readErr: tc.readErr, replies: tc.replies}
			e := Engine{Adapters: Adapters{RPC: probe}}
			c := domain.Config{Settings: domain.Settings{Services: map[string]domain.Connection{"svc": {Socket: "socket"}}}}
			j := journal{RunID: "run", Plan: Report{Project: "shop", Schemas: map[string]Schema{"svc": {ID: "svc"}}, Steps: []Step{{Service: "svc", Address: "bucket.a"}}}}
			op, err := e.remoteStep(context.Background(), c, j, 0, map[string]any{}, "changes.apply")
			if (err != nil) != tc.wantErr || op.State != tc.state || !reflect.DeepEqual(probe.calls, tc.calls) {
				t.Fatalf("state=%q err=%v calls=%v", op.State, err, probe.calls)
			}
		})
	}
}

type groupOutcomeProbe struct{ *outcomeProbe }

func (p *groupOutcomeProbe) Call(ctx context.Context, ep domain.Endpoint, method string, params any, result any) error {
	if method == "changes.plan" {
		p.calls = append(p.calls, method)
		return json.Unmarshal([]byte(`{"change":"create"}`), result)
	}
	return p.outcomeProbe.Call(ctx, ep, method, params, result)
}

func TestUncertainGroupReconcilesEachMember(t *testing.T) {
	for _, mode := range []string{"atomic", "independent"} {
		t.Run(mode, func(t *testing.T) {
			probe := &groupOutcomeProbe{&outcomeProbe{submitErr: &domain.RPCError{Code: "OUTCOME_UNKNOWN"}, replies: []operation{
				{ID: "one", State: "succeeded", Result: &binding{Key: "a"}},
				{ID: "two", State: "succeeded", Result: &binding{Key: "b"}},
			}}}
			adapters := testAdapters()
			adapters.RPC = probe
			e := Engine{Adapters: adapters}
			c := domain.Config{Settings: domain.Settings{Services: map[string]domain.Connection{"svc": {Socket: "socket"}}}}
			j := journal{RunID: "run", Keys: map[string]string{}, States: []string{"pending", "pending"}, Plan: Report{
				Project: "shop", Schemas: map[string]Schema{"svc": {ID: "svc"}},
				Steps:  []Step{{Service: "svc", Address: "bucket.a", Change: "create"}, {Service: "svc", Address: "bucket.b", Change: "create"}},
				Groups: []ChangeGroup{{ID: "g", Service: "svc", Mode: mode, Addresses: []string{"bucket.a", "bucket.b"}}},
			}}
			ok, err := e.executeReadyGroup(context.Background(), c, t.TempDir()+"/journal.json", &j)
			if err != nil || !ok || !reflect.DeepEqual(j.States, []string{"succeeded", "succeeded"}) ||
				!reflect.DeepEqual(probe.calls, []string{"changes.plan", "changes.plan", map[string]string{"atomic": "changes.apply_group", "independent": "changes.apply_batch"}[mode], "operations.status", "operations.status"}) {
				t.Fatalf("ok=%t err=%v states=%v calls=%v", ok, err, j.States, probe.calls)
			}
		})
	}
}
