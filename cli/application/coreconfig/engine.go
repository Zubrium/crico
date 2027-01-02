// Package coreconfig plans and executes resource-scoped Core operations.
package coreconfig

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"time"

	d "github.com/Zubrium/crico/cli/domain/coreconfig"
)

type Client interface {
	Describe(context.Context) (d.Description, error)
	Plan(context.Context, []d.Resource) ([]d.Planned, error)
	Apply(context.Context, d.Resource, string) (d.Receipt, error)
	Read(context.Context, d.ReadRequest) (json.RawMessage, error)
}

// Journal must hold an exclusive lock until Unlock returns.
type Journal interface {
	Lock() error
	Unlock() error
	Load() (d.Run, error)
	Save(d.Run) error
}

func id() (string, error) {
	b := make([]byte, 16)
	if _, e := rand.Read(b); e != nil {
		return "", e
	}
	return strconv.FormatInt(time.Now().UnixNano(), 10) + "-" + hex.EncodeToString(b), nil
}
func Plan(ctx context.Context, c Client, system string, resources []d.Resource) (d.PlannedFile, error) {
	p := d.PlannedFile{Version: "1", SystemID: system}
	if _, e := order(resources); e != nil {
		return p, e
	}
	for i := range resources {
		v, e := id()
		if e != nil {
			return p, e
		}
		resources[i].OperationID = v
	}
	plans, e := c.Plan(ctx, resources)
	if e != nil {
		return p, e
	}
	if len(plans) != len(resources) {
		return p, errors.New("incomplete plan")
	}
	for i, v := range plans {
		if v.Address != resources[i].Address || v.OperationID != resources[i].OperationID {
			return p, errors.New("invalid plan identity")
		}
	}
	p.Resources = plans
	return p, nil
}
func order(resources []d.Resource) ([]string, error) {
	by := map[string]d.Resource{}
	for _, r := range resources {
		if _, ok := by[r.Address]; ok {
			return nil, errors.New("duplicate resource")
		}
		by[r.Address] = r
	}
	state := map[string]int{}
	var out []string
	var visit func(string) error
	visit = func(a string) error {
		if state[a] == 1 {
			return errors.New("dependency cycle")
		}
		if state[a] == 2 {
			return nil
		}
		r, ok := by[a]
		if !ok {
			return errors.New("unknown dependency")
		}
		state[a] = 1
		deps := append([]string(nil), r.Dependencies...)
		sort.Strings(deps)
		for _, dep := range deps {
			if e := visit(dep); e != nil {
				return e
			}
		}
		state[a] = 2
		out = append(out, a)
		return nil
	}
	names := make([]string, 0, len(by))
	for a := range by {
		names = append(names, a)
	}
	sort.Strings(names)
	for _, a := range names {
		if e := visit(a); e != nil {
			return nil, e
		}
	}
	return out, nil
}
func Execute(ctx context.Context, c Client, system string, p d.PlannedFile, resources []d.Resource, j Journal) (d.Run, error) {
	var run d.Run
	if p.Version != "1" || p.SystemID != system || len(p.Resources) != len(resources) {
		return run, errors.New("plan identity mismatch")
	}
	desc, e := c.Describe(ctx)
	if e != nil {
		return run, e
	}
	if desc.SystemID != system {
		return run, errors.New("system mismatch")
	}
	plans := map[string]d.Planned{}
	for _, v := range p.Resources {
		if _, ok := plans[v.Address]; ok || len(v.Diagnostics) > 0 || v.Permission == "" {
			return run, errors.New("invalid or unapproved plan")
		}
		plans[v.Address] = v
	}
	by := map[string]d.Resource{}
	for i, r := range resources {
		v, ok := plans[r.Address]
		if !ok {
			return run, errors.New("resource set changed")
		}
		typ := ""
		for k := range desc.Resources {
			if len(r.Address) > len(k) && r.Address[:len(k)] == k && r.Address[len(k)] == '.' {
				typ = k
				break
			}
		}
		if typ == "" || desc.Resources[typ].SchemaDigest != v.SchemaDigest {
			return run, errors.New("schema changed")
		}
		r.OperationID = v.OperationID
		resources[i] = r
		by[r.Address] = r
	}
	sequence, e := order(resources)
	if e != nil {
		return run, e
	}
	b, e := json.Marshal(p)
	if e != nil {
		return run, e
	}
	sum := sha256.Sum256(b)
	digest := hex.EncodeToString(sum[:])
	if e = j.Lock(); e != nil {
		return run, e
	}
	defer j.Unlock()
	run, e = j.Load()
	if e != nil {
		return run, e
	}
	if run.PlanDigest == "" {
		run = d.Run{PlanDigest: digest, States: map[string]string{}}
	}
	if run.PlanDigest != digest || run.States == nil {
		return run, errors.New("journal belongs to another plan")
	}
	for _, a := range sequence {
		if e = ctx.Err(); e != nil {
			return run, e
		}
		r := by[a]
		v := plans[a]
		state := run.States[a]
		switch state {
		case "succeeded", "rejected":
			continue
		case "submitted", "unknown":
			raw, err := c.Read(ctx, d.ReadRequest{Source: "operation", OperationID: r.OperationID})
			var reply struct {
				Operation d.Receipt `json:"operation"`
			}
			if err != nil || json.Unmarshal(raw, &reply) != nil || reply.Operation.OperationID != r.OperationID || reply.Operation.Address != a || (reply.Operation.Status != "succeeded" && reply.Operation.Status != "rejected") {
				run.States[a] = "unknown"
			} else {
				run.States[a] = reply.Operation.Status
			}
			if e = j.Save(run); e != nil {
				return run, e
			}
			continue
		case "", "blocked":
		default:
			return run, errors.New("invalid journal state")
		}
		blocked := false
		for _, dep := range r.Dependencies {
			if run.States[dep] != "succeeded" {
				blocked = true
			}
		}
		if blocked {
			run.States[a] = "blocked"
			if e = j.Save(run); e != nil {
				return run, e
			}
			continue
		}
		run.States[a] = "submitted"
		if e = j.Save(run); e != nil {
			return run, e
		}
		receipt, err := c.Apply(ctx, r, v.Permission)
		if err != nil || receipt.OperationID != r.OperationID || receipt.Address != a || (receipt.Status != "succeeded" && receipt.Status != "rejected") {
			run.States[a] = "unknown"
		} else {
			run.States[a] = receipt.Status
		}
		if e = j.Save(run); e != nil {
			return run, e
		}
	}
	for _, state := range run.States {
		if state != "succeeded" {
			return run, fmt.Errorf("execution contains %s operations", state)
		}
	}
	return run, nil
}
