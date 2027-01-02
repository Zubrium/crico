package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	transport "github.com/Zubrium/crico/cli/domain"
)

// RollbackPlan proposes compensation for confirmed operations in reverse
// dependency order. It never writes to a service.
func (e Engine) RollbackPlan(ctx context.Context, id string) (Report, error) {
	var r Report
	path, err := e.journalPath(id)
	if err != nil {
		return r, err
	}
	b, err := e.readJournal(path)
	if err != nil {
		return r, err
	}
	var j journal
	if json.Unmarshal(b, &j) != nil || j.Version != "1" || j.RunID != id || j.Wave != len(j.History) || len(j.States) != len(j.Plan.Steps) || !validJournalStates(j.States) {
		return r, fmt.Errorf("invalid journal")
	}
	c, current, err := e.discover(ctx)
	if err != nil {
		return r, err
	}
	r = Report{Project: current.Project, Schemas: current.Schemas, Mode: "rollback", SourceRun: id}
	if current.Project != j.Plan.Project || !sameJSON(current.Schemas, j.Plan.Schemas) {
		return r, fmt.Errorf("service identity or schema changed")
	}
	if err = e.verifyManifest(current, false); err != nil {
		return r, err
	}
	plans := append(append([]Report(nil), j.History...), j.Plan)
	blocked := map[string]bool{}
	undo := map[string]int{}
	for wave := len(plans) - 1; wave >= 0; wave-- {
		p := plans[wave]
		for i := len(p.Steps) - 1; i >= 0; i-- {
			s := p.Steps[i]
			if s.Change == "noop" || s.Change == "read" || s.Change == "completed" || s.Change == "deferred" {
				continue
			}
			if wave == j.Wave && j.States[i] != "succeeded" && j.States[i] != "submitted" {
				if j.States[i] == "cancelled" || j.States[i] == "failed" || j.States[i] == "pending" || j.States[i] == "blocked" {
					continue
				}
				return r, fmt.Errorf("operation outcome requires reconciliation: %s", s.Address)
			}
			args := common(p.Schemas[s.Service], p.Project)
			args["idempotency_key"] = fmt.Sprintf("%s:%d:%d", id, wave, i)
			var op operation
			var details struct {
				ID          string `json:"operation_id"`
				Change      string `json:"change"`
				State       string `json:"state"`
				RollbackRef string `json:"rollback_ref"`
			}
			if err = e.call(ctx, c, s.Service, "operations.status", args, &details); err != nil {
				return r, fmt.Errorf("cannot verify source %s: %w", s.Address, err)
			}
			op.ID, op.State, op.RollbackRef = details.ID, details.State, details.RollbackRef
			if !validRemoteOperation(op) {
				return r, fmt.Errorf("invalid operation status for %s", s.Address)
			}
			if op.State == "failed" || op.State == "cancelled" {
				continue
			}
			if op.State != "succeeded" {
				return r, fmt.Errorf("operation outcome requires reconciliation: %s", s.Address)
			}
			step := Step{Service: s.Service, Address: s.Address, Change: "blocked", SourceOperationID: op.ID, RollbackRef: op.RollbackRef, SourceChange: s.Change}
			reason := ""
			if blocked[s.Address] {
				reason = "dependent compensation unavailable"
			}
			if op.RollbackRef == "" && reason == "" {
				reason = "compensation unavailable"
			}
			if reason == "" {
				q := common(p.Schemas[s.Service], p.Project)
				q["address"], q["source_run_id"], q["source_operation_id"], q["rollback_ref"] = s.Address, id, op.ID, op.RollbackRef
				var check planned
				if err = e.call(ctx, c, s.Service, "rollback.plan", q, &check); err != nil {
					if rpc, ok := err.(*transport.RPCError); ok && (rpc.Code == "UNSUPPORTED" || rpc.Code == "REVISION_CONFLICT" || rpc.Code == "ACCESS_DENIED") {
						reason = rpc.Code
					} else {
						return r, err
					}
				} else if check.Change == "completed" {
					step.Change = "completed"
				} else if check.Change != "rollback" {
					return r, fmt.Errorf("invalid rollback plan")
				} else {
					step.Change, step.ResourceKey, step.Revision = "rollback", check.Key, check.Revision
				}
			}
			if reason != "" {
				step.Reason = reason
				blocked[s.Address] = true
				for _, dep := range s.Dependencies {
					blocked[dep] = true
				}
			}
			r.Steps = append(r.Steps, step)
		}
	}
	linkCompensations(plans, r.Steps)

	for _, step := range r.Steps {
		if step.Change == "rollback" && step.SourceChange == "create" {
			undo[step.Service]++
		}
	}
	// Require separate full-deletion approval when compensation removes the
	// entire current inventory of a service.
	for service, count := range undo {
		items, err := e.inventory(ctx, c, service, r.Schemas[service], r.Project)
		if err != nil {
			return r, err
		}
		if count > 0 && count == len(items) {
			r.FullDeletion = append(r.FullDeletion, service)
		}
	}
	sort.Strings(r.FullDeletion)
	if err = e.evaluatePolicies(ctx, c, &r); err != nil {
		return r, err
	}
	return r, nil
}

// Reverse original execution edges so that a failed compensation cannot
// silently release the resources it still consumes.
func linkCompensations(plans []Report, undo []Step) {
	consumers := map[string][]string{}
	for _, p := range plans {
		for _, s := range p.Steps {
			for _, dep := range s.WaitFor {
				consumers[dep] = append(consumers[dep], s.Address)
			}
		}
	}
	known := map[string]string{}
	for i, step := range undo {
		seen := map[string]bool{}
		for _, dep := range consumers[step.Address] {
			state, found := known[dep]
			if !found || seen[dep] || state == "completed" {
				continue
			}
			seen[dep] = true
			undo[i].WaitFor = append(undo[i].WaitFor, dep)
			if state == "blocked" && step.Change == "rollback" {
				undo[i].Change = "blocked"
				undo[i].Reason = "dependent compensation unavailable"
			}
		}
		sort.Strings(undo[i].WaitFor)
		known[step.Address] = undo[i].Change
	}
}
