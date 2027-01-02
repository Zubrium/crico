package cli

import (
	"context"
	"encoding/json"
	"fmt"
	config "github.com/Zubrium/crico/cli/domain"
)

// Status reads the portable journal and reconciles submitted steps with the
// service. It never submits a mutation.
func (e Engine) Status(ctx context.Context, id string) (RunResult, error) {
	var out RunResult
	path, err := e.journalPath(id)
	if err != nil {
		return out, err
	}
	data, err := e.readJournal(path)
	if err != nil {
		return out, err
	}
	var j journal
	if json.Unmarshal(data, &j) != nil || j.Version != "1" || j.RunID != id || j.Wave != len(j.History) || len(j.States) != len(j.Plan.Steps) || !validJournalStates(j.States) {
		return out, fmt.Errorf("invalid journal")
	}
	out = runResult(j)
	if j.Next != nil {
		out.AwaitingApproval = true
		out.NextPlan = path[:len(path)-len("journal.json")] + "next-plan.json"
	}
	c, current, err := e.discover(ctx)
	if err != nil {
		return out, err
	}
	if current.Project != j.Plan.Project || !sameJSON(current.Schemas, j.Plan.Schemas) {
		return out, fmt.Errorf("service identity or schema changed")
	}
	for i, state := range j.States {
		if state != "submitted" && state != "unknown" {
			continue
		}
		s := j.Plan.Steps[i]
		p := common(j.Plan.Schemas[s.Service], j.Plan.Project)
		p["idempotency_key"] = fmt.Sprintf("%s:%d:%d", id, j.Wave, i)
		var op operation
		if err = e.call(ctx, c, s.Service, "operations.status", p, &op); err != nil {
			out.States[i], out.Steps[i].State = "unknown", "unknown"
			return out, fmt.Errorf("outcome unknown: %w", err)
		}
		if !validRemoteOperation(op) {
			out.States[i], out.Steps[i].State = "unknown", "unknown"
			return out, fmt.Errorf("invalid operation status; outcome requires reconciliation")
		}
		out.States[i] = op.State
		out.Steps[i].Phases, out.Steps[i].FailureDetails = op.Phases, op.FailureDetails
		out.Steps[i].State, out.Steps[i].OperationID, out.Steps[i].Failure = op.State, op.ID, op.Failure
	}
	return out, nil
}
func (e Engine) verifyCompleted(ctx context.Context, c config.Config, j journal) error {
	plans := append(append([]Report(nil), j.History...), j.Plan)
	for wave, p := range plans {
		for i, s := range p.Steps {
			if wave == j.Wave && j.States[i] != "succeeded" {
				continue
			}
			if s.Change == "noop" || s.Change == "completed" || s.Change == "deferred" || s.Change == "read" || s.Change == "blocked" {
				continue
			}
			args := common(p.Schemas[s.Service], p.Project)
			args["idempotency_key"] = fmt.Sprintf("%s:%d:%d", j.RunID, wave, i)
			var op operation
			if err := e.call(ctx, c, s.Service, "operations.status", args, &op); err != nil {
				return fmt.Errorf("cannot verify completed step %s: %w", s.Address, err)
			}
			if !validRemoteOperation(op) {
				return fmt.Errorf("invalid status for %s; outcome requires reconciliation", s.Address)
			}
			if op.State != "succeeded" {
				return fmt.Errorf("step %s is %s", s.Address, op.State)
			}
		}
	}
	return nil
}
