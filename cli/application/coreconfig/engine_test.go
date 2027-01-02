package coreconfig

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	d "github.com/Zubrium/crico/cli/domain/coreconfig"
)

type fake struct {
	calls   map[string]int
	lose    bool
	receipt map[string]d.Receipt
}

func (f *fake) Describe(context.Context) (d.Description, error) {
	return d.Description{SystemID: "system", Resources: map[string]d.Descriptor{"thing": {SchemaDigest: "schema"}}}, nil
}
func (f *fake) Plan(_ context.Context, rs []d.Resource) ([]d.Planned, error) {
	out := []d.Planned{}
	for _, r := range rs {
		out = append(out, d.Planned{Address: r.Address, OperationID: r.OperationID, Permission: "signed", SchemaDigest: "schema"})
	}
	return out, nil
}
func (f *fake) Apply(_ context.Context, r d.Resource, _ string) (d.Receipt, error) {
	f.calls[r.Address]++
	v := d.Receipt{Address: r.Address, OperationID: r.OperationID, Status: "succeeded"}
	f.receipt[r.OperationID] = v
	if f.lose && r.Address == "thing.a" {
		return d.Receipt{}, errors.New("response lost")
	}
	return v, nil
}
func (f *fake) Read(_ context.Context, r d.ReadRequest) (json.RawMessage, error) {
	return json.Marshal(map[string]any{"operation": f.receipt[r.OperationID]})
}

type journal struct{ r d.Run }

func (*journal) Lock() error            { return nil }
func (*journal) Unlock() error          { return nil }
func (j *journal) Load() (d.Run, error) { return j.r, nil }
func (j *journal) Save(r d.Run) error   { j.r = r; return nil }
func TestLostResponseBlocksOnlyDependentsAndRecovers(t *testing.T) {
	c := &fake{calls: map[string]int{}, receipt: map[string]d.Receipt{}, lose: true}
	rs := []d.Resource{{Address: "thing.a"}, {Address: "thing.b", Dependencies: []string{"thing.a"}}, {Address: "thing.c"}}
	p, e := Plan(context.Background(), c, "system", rs)
	if e != nil {
		t.Fatal(e)
	}
	j := &journal{}
	r, e := Execute(context.Background(), c, "system", p, rs, j)
	if e == nil || r.States["thing.a"] != "unknown" || r.States["thing.b"] != "blocked" || r.States["thing.c"] != "succeeded" {
		t.Fatal(r, e)
	}
	r, e = Execute(context.Background(), c, "system", p, rs, j)
	if e != nil || r.States["thing.b"] != "succeeded" || c.calls["thing.a"] != 1 || c.calls["thing.b"] != 1 || c.calls["thing.c"] != 1 {
		t.Fatal(r, e, c.calls)
	}
}
func TestUnknownReceiptNeverResubmits(t *testing.T) {
	c := &fake{calls: map[string]int{}, receipt: map[string]d.Receipt{}, lose: true}
	rs := []d.Resource{{Address: "thing.a"}}
	p, e := Plan(context.Background(), c, "system", rs)
	if e != nil {
		t.Fatal(e)
	}
	j := &journal{}
	_, _ = Execute(context.Background(), c, "system", p, rs, j)
	delete(c.receipt, rs[0].OperationID)
	r, e := Execute(context.Background(), c, "system", p, rs, j)
	if e == nil || r.States["thing.a"] != "unknown" || c.calls["thing.a"] != 1 {
		t.Fatal(r, e)
	}
}
