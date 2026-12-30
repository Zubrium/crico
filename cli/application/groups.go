package cli

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	config "github.com/Zubrium/crico/cli/domain"
	transport "github.com/Zubrium/crico/cli/domain"
)

type ChangeGroup struct {
	ID        string   `json:"id"`
	Service   string   `json:"service"`
	Mode      string   `json:"mode"`
	Addresses []string `json:"addresses"`
}

// Group only independent changes of an explicitly supported resource type.
// Sensitive and file inputs remain individual operations.
func planGroups(r *Report) {
	level := map[string]int{}
	type bucket struct {
		service, typ, dependencies string
		level                      int
	}
	buckets := map[bucket][]string{}
	for _, step := range r.Steps {
		n := 0
		for _, dep := range step.WaitFor {
			if level[dep]+1 > n {
				n = level[dep] + 1
			}
		}
		level[step.Address] = n
		if step.Change != "create" && step.Change != "update" && step.Change != "delete" {
			continue
		}
		if len(step.Secrets) > 0 || len(step.Files) > 0 {
			continue
		}
		s := r.Schemas[step.Service]
		typ, _, ok := strings.Cut(step.Address, ".")
		if !ok {
			continue
		}
		allowed := false
		for _, t := range append(append([]string(nil), s.AtomicTypes...), s.BatchTypes...) {
			if t == typ {
				allowed = true
			}
		}
		if !allowed {
			continue
		}
		for _, field := range s.Resources[typ].Fields {
			if sensitive(field) || field.Type == "file" {
				allowed = false
			}
		}
		if allowed {
			deps := append([]string(nil), step.WaitFor...)
			sort.Strings(deps)
			k := bucket{step.Service, typ, strings.Join(deps, "\x00"), n}
			buckets[k] = append(buckets[k], step.Address)
		}
	}
	keys := make([]bucket, 0, len(buckets))
	for key := range buckets {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.level != b.level {
			return a.level < b.level
		}
		if a.service != b.service {
			return a.service < b.service
		}
		if a.typ != b.typ {
			return a.typ < b.typ
		}
		return a.dependencies < b.dependencies
	})
	for _, key := range keys {
		addresses := buckets[key]
		sort.Strings(addresses)
		s := r.Schemas[key.service]
		for _, mode := range []struct {
			name  string
			max   int
			types []string
		}{{"atomic", s.AtomicGroupSize, s.AtomicTypes}, {"independent", s.BatchGroupSize, s.BatchTypes}} {
			supported := false
			for _, typ := range mode.types {
				supported = supported || typ == key.typ
			}
			if !supported || mode.max < 2 {
				continue
			}
			for len(addresses) >= 2 {
				n := mode.max
				if n > len(addresses) {
					n = len(addresses)
				}
				r.Groups = append(r.Groups, ChangeGroup{ID: fmt.Sprintf("%s-%d", mode.name, len(r.Groups)+1), Service: key.service, Mode: mode.name, Addresses: append([]string(nil), addresses[:n]...)})
				addresses = addresses[n:]
			}
		}
	}
	// All consumers of an atomic group depend on its complete confirmed outcome.
	for _, group := range r.Groups {
		if group.Mode != "atomic" {
			continue
		}
		members := map[string]bool{}
		for _, a := range group.Addresses {
			members[a] = true
		}
		for i, s := range r.Steps {
			seen := map[string]bool{}
			depends := false
			for _, d := range s.WaitFor {
				seen[d] = true
				depends = depends || members[d]
			}
			if !depends {
				continue
			}
			for _, a := range group.Addresses {
				if !seen[a] {
					r.Steps[i].WaitFor = append(r.Steps[i].WaitFor, a)
				}
			}
			sort.Strings(r.Steps[i].WaitFor)
		}
	}
}

// executeReadyGroup persists all intents before submitting one atomic request.
// Once submitted, recovery uses each member's idempotency key.
func (e Engine) executeReadyGroup(ctx context.Context, c config.Config, path string, j *journal) (bool, error) {
	index := map[string]int{}
	for i, step := range j.Plan.Steps {
		index[step.Address] = i
	}
	for _, group := range j.Plan.Groups {
		if group.Mode != "atomic" && group.Mode != "independent" || len(group.Addresses) < 2 {
			return false, errors.New("invalid change group")
		}
		indices := []int{}
		ready, blocked := true, false
		for _, addr := range group.Addresses {
			i, ok := index[addr]
			if !ok {
				return false, errors.New("invalid group address")
			}
			if j.States[i] != "pending" {
				ready = false
			}
			for _, dep := range j.Plan.Steps[i].WaitFor {
				d, ok := index[dep]
				if !ok {
					return false, errors.New("invalid group dependency")
				}
				switch j.States[d] {
				case "succeeded":
				case "failed", "blocked", "cancelled", "unknown":
					blocked = true
				default:
					ready = false
				}
			}
			indices = append(indices, i)
		}
		// A previously submitted group is reconciled through normal status calls.
		allPending := true
		for _, i := range indices {
			if j.States[i] != "pending" {
				allPending = false
			}
		}
		if !allPending {
			continue
		}
		if blocked {
			for _, i := range indices {
				j.States[i] = "blocked"
			}
			return true, e.writeJournal(path, *j)
		}
		if !ready {
			continue
		}
		items := make([]map[string]any, 0, len(indices))
		for _, i := range indices {
			p, _, err := e.prepareStep(ctx, c, *j, i)
			if err != nil {
				for _, n := range indices {
					j.States[n] = "failed"
					recordOutcome(j, j.Plan.Steps[n].Address, operation{State: "failed", Failure: "PREPARE_FAILED"})
				}
				return true, e.writeJournal(path, *j)
			}
			items = append(items, p)
		}
		for _, i := range indices {
			j.States[i] = "submitted"
		}
		if err := e.writeJournal(path, *j); err != nil {
			return true, err
		}
		p := common(j.Plan.Schemas[group.Service], j.Plan.Project)
		p["run_id"], p["group_id"], p["items"] = j.RunID, fmt.Sprintf("%s:%d:%s", j.RunID, j.Wave, group.ID), items
		var reply struct {
			Operations []operation `json:"operations"`
		}
		method := "changes.apply_group"
		if group.Mode == "independent" {
			method = "changes.apply_batch"
		}
		err := e.call(ctx, c, group.Service, method, p, &reply)
		if err != nil {
			var rpc *transport.RPCError
			if errors.As(err, &rpc) {
				for _, i := range indices {
					j.States[i] = "failed"
					recordOutcome(j, j.Plan.Steps[i].Address, operation{State: "failed", Failure: rpc.Code})
				}
				return true, e.writeJournal(path, *j)
			}
			// A lost response is reconciled using the same keys below.
		}
		for _, i := range indices {
			op, err := e.remoteStep(ctx, c, *j, i, nil, "")
			if err != nil {
				return true, fmt.Errorf("group outcome requires reconciliation: %w", err)
			}
			switch op.State {
			case "succeeded", "failed", "cancelled", "unknown":
			default:
				return true, errors.New("invalid group operation state")
			}
			j.States[i] = op.State
			recordOutcome(j, j.Plan.Steps[i].Address, op)
			if op.State == "succeeded" && j.Plan.Steps[i].Change != "delete" {
				if op.Result == nil || op.Result.Key == "" {
					return true, errors.New("missing group binding")
				}
				j.Keys[j.Plan.Steps[i].Address] = op.Result.Key
			}
		}
		return true, e.writeJournal(path, *j)
	}
	return false, nil
}
