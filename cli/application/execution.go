package cli

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	config "github.com/Zubrium/crico/cli/domain"
)

type binding struct {
	Project      string         `json:"project_id"`
	Address      string         `json:"address"`
	Key          string         `json:"resource_key"`
	Revision     string         `json:"revision"`
	Protected    bool           `json:"prevent_destroy"`
	Fields       map[string]any `json:"fields"`
	Dependencies []reference    `json:"dependencies"`
}
type planned struct {
	Change          string         `json:"change"`
	Key             string         `json:"resource_key"`
	Revision        *string        `json:"expected_revision"`
	Protected       bool           `json:"prevent_destroy"`
	Order           string         `json:"replacement_order"`
	EffectiveFields map[string]any `json:"effective_fields"`
}

func common(s Schema, project string) map[string]any {
	return map[string]any{"api_version": s.API, "service_id": s.ID, "schema_version": s.Version, "project_id": project}
}

// Approvals must be supplied by the caller for each execution. Full deletion
// requires a separate approval for every affected service.
type Approvals struct {
	Apply        bool
	FullDeletion []string
	Policies     []string
	Replacements []string
}
type RunResult struct {
	RunID            string        `json:"run_id"`
	States           []string      `json:"states"`
	NextPlan         string        `json:"next_plan,omitempty"`
	AwaitingApproval bool          `json:"awaiting_approval,omitempty"`
	Steps            []StepOutcome `json:"steps,omitempty"`
}
type OperationPhase struct {
	PhaseID     string `json:"phase_id"`
	State       string `json:"state"`
	Change      string `json:"change"`
	ResourceKey string `json:"resource_key,omitempty"`
}
type StepOutcome struct {
	Phases         []OperationPhase `json:"phases,omitempty"`
	FailureDetails *ErrorDetails    `json:"failure_details,omitempty"`

	Address     string   `json:"address"`
	State       string   `json:"state"`
	OperationID string   `json:"operation_id,omitempty"`
	Failure     string   `json:"failure,omitempty"`
	BlockedBy   []string `json:"blocked_by,omitempty"`
}
type journal struct {
	Version          string                 `json:"version"`
	RunID            string                 `json:"run_id"`
	Plan             Report                 `json:"plan"`
	States           []string               `json:"states"`
	Started          time.Time              `json:"started"`
	Keys             map[string]string      `json:"resource_keys"`
	Wave             int                    `json:"wave"`
	Next             *Report                `json:"next,omitempty"`
	History          []Report               `json:"history,omitempty"`
	CompletedActions map[string]bool        `json:"completed_actions,omitempty"`
	Outcomes         map[string]StepOutcome `json:"outcomes,omitempty"`
}

func runResult(j journal) RunResult {
	r := RunResult{RunID: j.RunID, States: append([]string(nil), j.States...)}
	states := make(map[string]string, len(j.Plan.Steps))
	for i, step := range j.Plan.Steps {
		if i < len(j.States) {
			states[step.Address] = j.States[i]
		}
	}
	for i, step := range j.Plan.Steps {
		if i >= len(j.States) {
			break
		}
		out := j.Outcomes[step.Address]
		out.Address, out.State = step.Address, j.States[i]
		if out.State == "blocked" {
			for _, dep := range step.WaitFor {
				if state, ok := states[dep]; ok && state != "succeeded" {
					out.BlockedBy = append(out.BlockedBy, dep)
				}
			}
		}
		r.Steps = append(r.Steps, out)
	}
	return r
}

func recordOutcome(j *journal, address string, op operation) {
	if j.Outcomes == nil {
		j.Outcomes = map[string]StepOutcome{}
	}
	j.Outcomes[address] = StepOutcome{Address: address, State: op.State, OperationID: op.ID, Failure: op.Failure, Phases: op.Phases, FailureDetails: op.FailureDetails}
}

type operation struct {
	Phases         []OperationPhase `json:"phases,omitempty"`
	FailureDetails *ErrorDetails    `json:"failure_details,omitempty"`

	ID          string   `json:"operation_id"`
	State       string   `json:"state"`
	Failure     string   `json:"failure"`
	Result      *binding `json:"result"`
	RollbackRef string   `json:"rollback_ref"`
}

func sameJSON(a, b any) bool {
	x, ex := json.Marshal(a)
	y, ey := json.Marshal(b)
	return ex == nil && ey == nil && string(x) == string(y)
}
func approve(p Report, a Approvals) error {
	if !a.Apply {
		return errors.New("explicit apply approval required")
	}
	for _, s := range p.Steps {
		if s.Change == "replace" {
			ok := false
			for _, addr := range a.Replacements {
				if addr == s.Address {
					ok = true
				}
			}
			if !ok {
				return fmt.Errorf("explicit replacement approval required for %s", s.Address)
			}
		}
	}
	for _, d := range p.Policies {
		if d.Effect == "deny" {
			return fmt.Errorf("policy %s denied execution: %s", d.ID, d.Reason)
		}
		if d.Effect == "require_approval" {
			ok := false
			for _, id := range a.Policies {
				if id == d.ID {
					ok = true
				}
			}
			if !ok {
				return fmt.Errorf("explicit policy approval required for %s", d.ID)
			}
		} else if d.Effect != "allow" {
			return fmt.Errorf("unknown policy decision %s", d.ID)
		}
	}
	for _, name := range p.FullDeletion {
		found := false
		for _, approved := range a.FullDeletion {
			if approved == name {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("explicit full deletion approval required for %s", name)
		}
	}
	return nil
}
func runID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
func (e Engine) journalPath(id string) (string, error) {
	b, err := hex.DecodeString(id)
	if err != nil || len(b) != 16 || strings.ToLower(id) != id {
		return "", errors.New("invalid run id")
	}
	return filepath.Join(e.Dir, ".crico", "runs", id, "journal.json"), nil
}

// Apply verifies that the approved plan still matches a fresh plan, then
// persists each intent before sending it. A failed call can be resumed by ID.
func (e Engine) Apply(ctx context.Context, plan Report, approvals Approvals) (RunResult, error) {
	var result RunResult
	if err := approve(plan, approvals); err != nil {
		return result, err
	}
	fresh, err := e.replan(ctx, plan)
	if err != nil {
		return result, err
	}
	if !sameJSON(plan, fresh) {
		return result, errors.New("plan changed; review a new plan")
	}
	if _, err = e.Manifest(ctx, false); err != nil {
		return result, err
	}
	for _, step := range plan.Steps {
		if step.Change != "read" && !plan.Schemas[step.Service].Capabilities["apply"] {
			return result, errors.New("service does not support apply")
		}
	}
	id, err := runID()
	if err != nil {
		return result, err
	}
	path, _ := e.journalPath(id)
	j := journal{Version: "1", RunID: id, Plan: plan, States: make([]string, len(plan.Steps)), Started: time.Now().UTC(), Keys: map[string]string{}}
	for i, s := range plan.Steps {
		if s.Change == "completed" {
			j.States[i] = "succeeded"
		} else if s.Change == "blocked" {
			j.States[i] = "blocked"
		} else if s.Change == "read" {
			j.States[i] = "succeeded"
		} else if s.Change == "noop" {
			j.States[i] = "succeeded"
			j.Keys[s.Address] = s.ResourceKey
		} else if s.Change == "deferred" {
			j.States[i] = "deferred"
		} else {
			j.States[i] = "pending"
		}
	}
	if err = e.writeJournal(path, j); err != nil {
		return result, err
	}
	return e.execute(ctx, path, j)
}

// Resume reconciles submitted requests by idempotency key before continuing.
func (e Engine) Resume(ctx context.Context, id string, approvals Approvals) (RunResult, error) {
	var j journal
	path, err := e.journalPath(id)
	if err != nil {
		return RunResult{}, err
	}
	b, err := e.readJournal(path)
	if err != nil {
		return RunResult{}, err
	}
	if json.Unmarshal(b, &j) != nil || j.Version != "1" || j.RunID != id || j.Wave != len(j.History) || len(j.States) != len(j.Plan.Steps) || !validJournalStates(j.States) {
		return RunResult{}, errors.New("invalid journal")
	}
	if err = approve(j.Plan, approvals); err != nil {
		return RunResult{}, err
	}
	if j.Next != nil {
		return RunResult{RunID: id, States: j.States, NextPlan: filepath.Join(filepath.Dir(path), "next-plan.json"), AwaitingApproval: true}, nil
	}
	c, current, err := e.discover(ctx)
	if err != nil {
		return RunResult{}, err
	}
	if current.Project != j.Plan.Project || !sameJSON(current.Schemas, j.Plan.Schemas) {
		return RunResult{}, errors.New("service identity or schema changed")
	}
	if err = e.verifyManifest(current, false); err != nil {
		return RunResult{}, err
	}
	if err = e.verifyCompleted(ctx, c, j); err != nil {
		return RunResult{}, err
	}
	recheck := j.Plan
	recheck.Policies = nil
	if err = e.evaluatePolicies(ctx, c, &recheck); err != nil {
		return RunResult{}, err
	}
	if !sameJSON(recheck.Policies, j.Plan.Policies) {
		return RunResult{}, errors.New("policy decision changed; build a new plan")
	}
	// Reconcile uncertain effects by key. Only dependency-blocked work
	// may become pending again. Explicitly blocked compensations stay blocked.
	for i, state := range j.States {
		if state == "unknown" {
			j.States[i] = "submitted"
		}
		if state == "blocked" && j.Plan.Steps[i].Change != "blocked" && len(j.Plan.Steps[i].WaitFor) > 0 {
			j.States[i] = "pending"
		}
	}
	return e.execute(ctx, path, j)
}

// prepareStep rechecks the approved intent immediately before submission.
func (e Engine) prepareStep(ctx context.Context, c config.Config, j journal, i int) (map[string]any, string, error) {
	step := j.Plan.Steps[i]
	s := j.Plan.Schemas[step.Service]
	desired := make(map[string]any, len(step.Desired)+len(step.Secrets))
	for k, v := range step.Desired {
		desired[k] = v
	}
	sources := map[string]SecretRef{}
	for k, v := range step.Secrets {
		sources[k] = v.Source
	}
	secrets, _, err := e.bindSecrets(ctx, c, step.Service, s, j.Plan.Schemas, j.Plan.Project, step.Address, sources, step.Secrets)
	if err != nil {
		return nil, "", err
	}
	for k, v := range secrets {
		desired[k] = v
	}
	pp := common(s, j.Plan.Project)
	pp["address"] = step.Address
	if len(step.IgnoreChanges) > 0 {
		pp["ignore_changes"] = step.IgnoreChanges
	}
	var refs []reference
	if step.Change != "move" && step.Change != "delete" && step.Change != "adopt" && step.Change != "rollback" {
		refs, err = e.resolveRefs(ctx, c, j, step.Dependencies)
		if err != nil {
			return nil, "", err
		}
		pp["dependencies"] = refs
	}
	pp["protect_set"], pp["prevent_destroy"] = step.ProtectSet, step.PreventDestroy
	method := "changes.plan"
	switch step.Change {
	case "rollback":
		method = "rollback.plan"
		pp["source_run_id"], pp["source_operation_id"], pp["rollback_ref"] = j.Plan.SourceRun, step.SourceOperationID, step.RollbackRef
	case "action":
		pp["desired"] = map[string]any{"kind": "action", "fields": desired}
	case "adopt":
		pp["desired"] = map[string]any{"kind": "adopt"}
		pp["resource_key"], pp["revision"] = step.ResourceKey, step.Revision
	case "move":
		pp["desired"] = map[string]any{"kind": "move", "from": step.From}
	case "delete":
		pp["desired"] = map[string]any{"kind": "delete"}
	case "create", "update", "binding_update", "replace":
		pp["desired"] = map[string]any{"kind": "resource", "fields": desired}
	default:
		return nil, "", fmt.Errorf("unsupported change %s", step.Change)
	}
	var check planned
	if err = e.call(ctx, c, step.Service, method, pp, &check); err != nil {
		return nil, "", err
	}
	if check.Change != step.Change || check.Key != step.ResourceKey || !sameJSON(check.Revision, step.Revision) {
		return nil, "", errors.New("approved step changed; build a new plan")
	}
	if step.Change == "replace" && check.Order != step.ReplacementOrder {
		return nil, "", errors.New("replacement order changed")
	}
	if len(step.IgnoreChanges) > 0 && !sameJSON(check.EffectiveFields, step.Desired) {
		return nil, "", errors.New("ignored fields changed; build a new plan")
	}
	params := common(s, j.Plan.Project)
	params["run_id"], params["step_id"] = j.RunID, fmt.Sprint(i)
	params["idempotency_key"] = fmt.Sprintf("%s:%d:%d", j.RunID, j.Wave, i)
	params["address"], params["change"] = step.Address, step.Change
	params["expected_revision"], params["resource_key"] = step.Revision, step.ResourceKey
	params["inputs"], params["prevent_destroy"], params["protect_set"], params["from"] = desired, step.PreventDestroy, step.ProtectSet, step.From
	if len(step.Secrets) > 0 {
		bindings := map[string]string{}
		for k, v := range step.Secrets {
			bindings[k] = v.Binding
		}
		params["secret_bindings"] = bindings
	}
	if refs != nil {
		params["dependencies"] = refs
	}
	if step.Change == "rollback" {
		params["source_run_id"], params["source_operation_id"], params["rollback_ref"] = j.Plan.SourceRun, step.SourceOperationID, step.RollbackRef
	}
	method = "changes.apply"
	if step.Change == "adopt" {
		method = "resources.adopt"
		params["revision"] = step.Revision
	}
	return params, method, nil
}

func (e Engine) remoteStep(ctx context.Context, c config.Config, j journal, i int, params map[string]any, method string) (operation, error) {
	step := j.Plan.Steps[i]
	s := j.Plan.Schemas[step.Service]
	key := fmt.Sprintf("%s:%d:%d", j.RunID, j.Wave, i)
	status := common(s, j.Plan.Project)
	status["idempotency_key"] = key
	var op operation
	if method != "" {
		if err := e.uploadFiles(ctx, c, s, j.Plan.Project, step, params); err != nil {
			return op, err
		}
		err := e.call(ctx, c, step.Service, method, params, &op)
		if detail, denied := submissionRejected(err); denied {
			return operation{State: "failed", Failure: detail.Code, FailureDetails: detail}, nil
		}
		if err != nil || !validRemoteOperation(op) {
			// A failed or malformed reply cannot establish whether the write
			// happened. Discard partial decoding before looking up the key.
			op = operation{}
		}
	}
	if op.ID == "" {
		if err := e.call(ctx, c, step.Service, "operations.status", status, &op); err != nil {
			return op, fmt.Errorf("submission outcome requires reconciliation: %w", err)
		}
	}
	if !validRemoteOperation(op) {
		return op, fmt.Errorf("invalid operation status; outcome requires reconciliation")
	}
	for op.State == "running" || op.State == "cancel_requested" {
		select {
		case <-ctx.Done():
			return op, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
		status = common(s, j.Plan.Project)
		status["operation_id"] = op.ID
		var next operation
		if err := e.call(ctx, c, step.Service, "operations.status", status, &next); err != nil {
			return op, err
		}
		if !validRemoteOperation(next) || next.ID != op.ID {
			return op, fmt.Errorf("invalid operation status; outcome requires reconciliation")
		}
		op = next
	}
	return op, nil
}

func (e Engine) execute(ctx context.Context, path string, j journal) (RunResult, error) {
	result := func() RunResult { return runResult(j) }
	if !validJournalStates(j.States) {
		return result(), errors.New("invalid journal state")
	}
	c, err := e.load()
	if err != nil {
		return result(), err
	}
	limit := e.MaxParallelism
	if limit < 0 {
		return result(), errors.New("invalid parallelism")
	}
	if limit == 0 {
		limit = 4
	}
	if j.Plan.Mode == "rollback" {
		limit = 1
	}
	work, cancel := context.WithCancel(ctx)
	defer cancel()
	type completion struct {
		index int
		op    operation
		err   error
	}
	done := make(chan completion, len(j.Plan.Steps))
	active := map[int]string{}
	counts := map[string]int{}
	index := map[string]int{}
	groupMember := map[string]bool{}
	for _, group := range j.Plan.Groups {
		for _, addr := range group.Addresses {
			groupMember[addr] = true
		}
	}
	for i, step := range j.Plan.Steps {
		index[step.Address] = i
	}
	for {
		if err := work.Err(); err != nil {
			return result(), err
		}
		if len(active) == 0 && len(j.Plan.Groups) > 0 {
			handled, groupErr := e.executeReadyGroup(work, c, path, &j)
			if groupErr != nil {
				return result(), groupErr
			}
			if handled {
				continue
			}
		}
		progress := false
		for i, step := range j.Plan.Steps {
			state := j.States[i]
			if state != "pending" && state != "submitted" {
				continue
			}
			if state == "pending" && groupMember[step.Address] {
				continue
			}
			if _, running := active[i]; running {
				continue
			}
			service, ok := j.Plan.Schemas[step.Service]
			if !ok || !service.Capabilities["apply"] || service.MaxParallelism <= 0 {
				return result(), errors.New("invalid service in journal")
			}
			if state == "pending" {
				ready, blocked := true, false
				for _, dep := range step.WaitFor {
					n, ok := index[dep]
					if !ok {
						return result(), fmt.Errorf("missing dependency %s", dep)
					}
					switch j.States[n] {
					case "succeeded":
					case "failed", "cancelled", "blocked", "unknown":
						blocked = true
					default:
						ready = false
					}
				}
				if blocked {
					j.States[i] = "blocked"
					progress = true
					continue
				}
				if !ready {
					continue
				}
			}
			if len(active) >= limit || counts[service.ID] >= service.MaxParallelism {
				continue
			}
			var params map[string]any
			method := ""
			if state == "pending" {
				params, method, err = e.prepareStep(work, c, j, i)
				if err != nil {
					j.States[i] = "failed"
					recordOutcome(&j, step.Address, operation{State: "failed", Failure: "PREPARE_FAILED"})
					progress = true
					continue
				}
				j.States[i] = "submitted"
				if err = e.writeJournal(path, j); err != nil {
					return result(), err
				}
			}
			active[i] = service.ID
			counts[service.ID]++
			snapshot := j
			go func(i int, p map[string]any, method string) {
				op, err := e.remoteStep(work, c, snapshot, i, p, method)
				done <- completion{i, op, err}
			}(i, params, method)
			progress = true
		}
		if len(active) == 0 {
			if progress {
				continue
			}
			break
		}
		var completed completion
		select {
		case completed = <-done:
		case <-ctx.Done():
			return result(), ctx.Err()
		}
		i := completed.index
		counts[active[i]]--
		delete(active, i)
		step := j.Plan.Steps[i]
		if completed.err != nil {
			// Keep the durable submitted state for reconciliation on resume.
			if err = e.writeJournal(path, j); err != nil {
				return result(), err
			}
			return result(), fmt.Errorf("run %s: outcome unknown for %s: %w", j.RunID, step.Address, completed.err)
		}
		switch completed.op.State {
		case "succeeded":
			if step.Change == "action" {
				if j.CompletedActions == nil {
					j.CompletedActions = map[string]bool{}
				}
				j.CompletedActions[step.Address] = true
			} else if step.Change != "delete" && !(step.Change == "rollback" && step.SourceChange == "create") {
				if completed.op.Result == nil || completed.op.Result.Key == "" {
					return result(), errors.New("missing confirmed resource binding")
				}
				if j.Keys == nil {
					j.Keys = map[string]string{}
				}
				j.Keys[step.Address] = completed.op.Result.Key
			}
			j.States[i] = "succeeded"
		case "failed", "cancelled", "unknown":
			j.States[i] = completed.op.State
		default:
			return result(), fmt.Errorf("run %s: operation outcome unknown", j.RunID)
		}
		recordOutcome(&j, step.Address, completed.op)
		if err = e.writeJournal(path, j); err != nil {
			return result(), err
		}
	}
	for _, state := range j.States {
		if state == "failed" || state == "cancelled" || state == "blocked" || state == "unknown" || state == "pending" || state == "submitted" {
			if err = e.writeJournal(path, j); err != nil {
				return result(), err
			}
			return result(), fmt.Errorf("run %s: incomplete operations", j.RunID)
		}
	}
	if err = e.writeJournal(path, j); err != nil {
		return result(), err
	}
	if len(j.Plan.Deferred) > 0 {
		next, err := e.replan(ctx, j.Plan)
		if err != nil {
			return result(), err
		}
		next.PriorDeletions = j.Plan.PriorDeletions + confirmedDeletions(j)
		next.Policies = nil
		if err = e.evaluatePolicies(ctx, c, &next); err != nil {
			return result(), err
		}
		markCompleted(&next, j.CompletedActions)
		pathNext := filepath.Join(filepath.Dir(path), "next-plan.json")
		payload, err := json.MarshalIndent(map[string]any{"version": "1", "status": "awaiting_approval", "result": next}, "", "  ")
		if err != nil {
			return result(), err
		}
		if err = e.Adapters.Journal.Write(pathNext, payload); err != nil {
			return result(), err
		}
		j.Next = &next
		if err = e.writeJournal(path, j); err != nil {
			return result(), err
		}
		out := result()
		out.NextPlan, out.AwaitingApproval = pathNext, true
		return out, nil
	}
	return result(), nil
}

// Continue approves the saved next wave of an existing run. Any change to the
// saved or freshly calculated plan requires a new review.
func (e Engine) Continue(ctx context.Context, id string, plan Report, approvals Approvals) (RunResult, error) {
	var empty RunResult
	path, err := e.journalPath(id)
	if err != nil {
		return empty, err
	}
	data, err := e.readJournal(path)
	if err != nil {
		return empty, err
	}
	var j journal
	if json.Unmarshal(data, &j) != nil || j.Version != "1" || j.RunID != id || len(j.States) != len(j.Plan.Steps) || !validJournalStates(j.States) || j.Wave != len(j.History) || j.Next == nil {
		return empty, errors.New("run has no pending approval")
	}
	if !sameJSON(plan, *j.Next) {
		return empty, errors.New("plan differs from pending wave")
	}
	if err = approve(plan, approvals); err != nil {
		return empty, err
	}
	fresh, err := e.replan(ctx, plan)
	if err != nil {
		return empty, err
	}
	fresh.PriorDeletions = plan.PriorDeletions
	fresh.Policies = nil
	c, err := e.load()
	if err != nil {
		return empty, err
	}
	if err = e.evaluatePolicies(ctx, c, &fresh); err != nil {
		return empty, err
	}
	markCompleted(&fresh, j.CompletedActions)
	if !sameJSON(plan, fresh) {
		return empty, errors.New("plan changed; review a new plan")
	}
	if err = e.verifyCompleted(ctx, c, j); err != nil {
		return empty, err
	}
	if _, err = e.Manifest(ctx, false); err != nil {
		return empty, err
	}
	j.History = append(j.History, j.Plan)
	j.Wave++
	j.Plan = plan
	j.Next = nil
	j.Outcomes = nil
	j.States = make([]string, len(plan.Steps))
	if j.Keys == nil {
		j.Keys = map[string]string{}
	}
	for i, s := range plan.Steps {
		switch s.Change {
		case "noop", "completed":
			j.States[i] = "succeeded"
			j.Keys[s.Address] = s.ResourceKey
		case "read":
			j.States[i] = "succeeded"
		case "blocked":
			j.States[i] = "blocked"
		case "deferred":
			j.States[i] = "deferred"
		default:
			j.States[i] = "pending"
		}
	}
	if err = e.writeJournal(path, j); err != nil {
		return empty, err
	}
	return e.execute(ctx, path, j)
}
func confirmedDeletions(j journal) int {
	n := 0
	for i, s := range j.Plan.Steps {
		if i >= len(j.States) || j.States[i] != "succeeded" {
			continue
		}
		if s.Change == "delete" || s.Change == "replace" || s.Change == "rollback" && s.SourceChange == "create" {
			n++
		}
	}
	return n
}
func markCompleted(plan *Report, completed map[string]bool) {
	for i, s := range plan.Steps {
		if s.Change == "action" && completed[s.Address] {
			plan.Steps[i].Change = "completed"
		}
	}
}
func (e Engine) replan(ctx context.Context, plan Report) (Report, error) {
	switch plan.Mode {
	case "":
		return e.Plan(ctx)
	case "destroy":
		return e.DestroyPlan(ctx)
	case "target":
		return e.PlanTarget(ctx, plan.Targets)
	case "adopt":
		if len(plan.Steps) != 1 || plan.Steps[0].Revision == nil {
			return Report{}, errors.New("invalid adoption plan")
		}
		s := plan.Steps[0]
		return e.AdoptPlan(ctx, s.Service, s.Address, s.ResourceKey, *s.Revision)
	case "rollback":
		return e.RollbackPlan(ctx, plan.SourceRun)
	default:
		return Report{}, errors.New("unknown plan mode")
	}
}
