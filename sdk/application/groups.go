package sdk

import (
	"context"
	"errors"
	"strings"
	"time"
)

// AtomicGroup is an opt-in product transaction. Apply must commit every
// mutation together or none. Return ErrUnknown if commit cannot be confirmed.
type AtomicGroup struct {
	MaxSize int
	Types   []string
	Apply   func(context.Context, []GroupMutation) (map[string]MutationResult, error)
}

// BatchGroup processes independent mutations. Each result is keyed by step ID.
// An omitted result or a panic leaves that step's outcome unknown.
type BatchGroup struct {
	MaxSize int
	Types   []string
	Apply   func(context.Context, []GroupMutation) map[string]BatchResult
}
type BatchResult struct {
	Result MutationResult
	Err    error
}
type GroupMutation struct {
	StepID string
	Mutation
}

func (s *Server) groupBefore(st *State, q params) (*Binding, error) {
	b, found := st.Bindings[bindingKey(q.ProjectID, q.Address)]
	if q.Change == Create {
		if found || q.Expected != nil {
			return nil, ErrConflict
		}
	} else {
		if !found || q.Expected == nil || b.Revision != *q.Expected || b.ResourceKey != q.ResourceKey {
			return nil, ErrConflict
		}
		if q.Change == Delete && b.PreventDestroy {
			return nil, ErrDenied
		}
		if q.Change == Update {
			typ, _, _ := strings.Cut(q.Address, ".")
			for name, f := range s.types[typ].resource.Fields {
				if f.Replace && !same(b.Fields[name], q.Inputs[name]) {
					return nil, ErrConflict
				}
			}
		}
	}
	for _, op := range st.Operations {
		if op.ProjectID == q.ProjectID && op.Address == q.Address && (op.State == "running" || op.State == "cancel_requested" || op.State == "unknown") {
			return nil, ErrConflict
		}
	}
	if found {
		return &b, nil
	}
	return nil, nil
}

func (s *Server) applyGroup(ctx context.Context, p params, independent bool) (any, error) {
	var max int
	var types []string
	if independent && s.batchGroup != nil {
		max, types = s.batchGroup.MaxSize, s.batchGroup.Types
	} else if !independent && s.atomicGroup != nil {
		max, types = s.atomicGroup.MaxSize, s.atomicGroup.Types
	}
	if max == 0 || s.store == nil || p.GroupID == "" || len(p.GroupID) > 128 || p.RunID == "" ||
		len(p.GroupItems) < 2 || len(p.GroupItems) > max {
		return nil, ErrUnsupported
	}
	access, ok := ctx.Value(accessRequestKey{}).(AccessRequest)
	if !ok {
		return nil, ErrDenied
	}
	seenAddress, seenStep, seenKey := map[string]bool{}, map[string]bool{}, map[string]bool{}
	items := append([]params(nil), p.GroupItems...)
	for i := range items {
		q := &items[i]
		typ, _, valid := strings.Cut(q.Address, ".")
		entry, found := s.types[typ]
		supported := false
		for _, t := range types {
			if t == typ {
				supported = true
			}
		}
		if !valid || !found || !supported || q.API != p.API || q.ID != s.id || q.Schema != s.version ||
			q.ProjectID != p.ProjectID || q.RunID != p.RunID || q.StepID == "" || q.Key == "" ||
			seenAddress[q.Address] || seenStep[q.StepID] || seenKey[q.Key] {
			return nil, ErrConflict
		}
		seenAddress[q.Address], seenStep[q.StepID], seenKey[q.Key] = true, true, true
		if q.Change != Create && q.Change != Update && q.Change != Delete {
			return nil, ErrUnsupported
		}
		for _, field := range entry.resource.Fields {
			if field.ContainsSensitive() || field.Type == "file" {
				return nil, ErrUnsupported
			}
		}
		if q.Change == Create && entry.handlers.Create == nil || q.Change == Update && entry.handlers.Update == nil ||
			q.Change == Delete && entry.handlers.Delete == nil {
			return nil, ErrUnsupported
		}
		if q.Change != Delete {
			var err error
			q.Inputs, err = entry.resource.Normalize(q.Inputs)
			if err != nil {
				return nil, ErrConflict
			}
		}
		check := access
		check.Method, check.Address, check.StepID, check.IdempotencyKey, check.ResourceKey, check.Change =
			"changes.apply", q.Address, q.StepID, q.Key, q.ResourceKey, q.Change
		decision, err := s.access.Check(ctx, check)
		if err != nil || !decision.Allowed {
			return nil, ErrDenied
		}
		if q.Change != Delete {
			if err := entry.checkInputs(q.Address, q.Inputs, nil); err != nil {
				return nil, err
			}
		}
	}
	ops := make([]Operation, len(items))
	mutations := make([]GroupMutation, len(items))
	tokens := []LeaseToken{}
	fresh := false
	err := s.store.Update(ctx, func(st *State) error {
		st.Init()
		s.pruneState(st, time.Now())
		existing := 0
		for i, q := range items {
			key := q.ProjectID + "\x00" + q.Key
			if id, ok := st.Keys[key]; ok {
				op, found := st.Operations[id]
				if !found || op.GroupID != p.GroupID || op.Intent != q.Address+"\x00"+s.hashIntent(q) {
					return ErrConflict
				}
				ops[i] = op
				existing++
			}
		}
		if existing != 0 {
			if existing != len(items) {
				return ErrConflict
			}
			total := 0
			for _, op := range st.Operations {
				if op.ProjectID == p.ProjectID && op.GroupID == p.GroupID {
					total++
				}
			}
			if total != len(items) {
				return ErrConflict
			}
			return nil
		}
		for _, op := range st.Operations {
			if op.ProjectID == p.ProjectID && op.GroupID == p.GroupID {
				return ErrConflict
			}
		}
		active := map[string]bool{}
		for _, op := range st.Operations {
			if op.State == "running" || op.State == "cancel_requested" {
				key := op.GroupID
				if key == "" {
					key = op.ID
				}
				active[key] = true
			}
		}
		if len(active) >= s.maxParallelism {
			return ErrConflict
		}
		var projectLease LeaseToken
		if s.lockScope == "project" {
			var err error
			projectLease, err = acquire(st, LeaseRequest{Project: p.ProjectID, Owner: p.GroupID}, time.Now(), 30*time.Second)
			if err != nil {
				return err
			}
			tokens = append(tokens, projectLease)
		}
		for i, q := range items {
			before, itemErr := s.groupBefore(st, q)
			if itemErr != nil && !independent {
				return itemErr
			}
			op := Operation{ID: id(), GroupID: p.GroupID, ProjectID: q.ProjectID, RunID: q.RunID, StepID: q.StepID, Key: q.Key,
				Intent: q.Address + "\x00" + s.hashIntent(q), Address: q.Address, Change: q.Change, State: "running", Created: time.Now().UTC()}
			if itemErr != nil {
				op.State, op.Failure, op.Finished = "failed", publicCode(itemErr), time.Now().UTC()
				st.Operations[op.ID], st.Keys[q.ProjectID+"\x00"+q.Key], st.KeyIntents[q.ProjectID+"\x00"+q.Key] = op, op.ID, op.Intent
				st.KeyExpires[q.ProjectID+"\x00"+q.Key] = op.Created.Add(s.keyTTL)
				ops[i] = op
				enqueue(st, s.id, op, s.subscriptions, "operation.failed")
				continue
			}
			token := projectLease
			if s.lockScope != "project" {
				var err error
				token, err = acquire(st, LeaseRequest{Project: q.ProjectID, Resource: q.Address, Owner: op.ID}, time.Now(), 30*time.Second)
				if err != nil {
					if !independent {
						return err
					}
					op.State, op.Failure, op.Finished = "failed", publicCode(err), time.Now().UTC()
					st.Operations[op.ID], st.Keys[q.ProjectID+"\x00"+q.Key], st.KeyIntents[q.ProjectID+"\x00"+q.Key] = op, op.ID, op.Intent
					st.KeyExpires[q.ProjectID+"\x00"+q.Key] = op.Created.Add(s.keyTTL)
					ops[i] = op
					enqueue(st, s.id, op, s.subscriptions, "operation.failed")
					continue
				}
				tokens = append(tokens, token)
			}
			st.OperationLeases[op.ID] = token
			st.Pending[op.ID] = Pending{Project: q.ProjectID, Address: q.Address, ResourceKey: q.ResourceKey, Change: q.Change, Inputs: q.Inputs,
				Before: before, PreventDestroy: q.PreventDestroy, ProtectSet: q.ProtectSet, Dependencies: q.Dependencies}
			st.Operations[op.ID], st.Keys[q.ProjectID+"\x00"+q.Key], st.KeyIntents[q.ProjectID+"\x00"+q.Key] = op, op.ID, op.Intent
			st.KeyExpires[q.ProjectID+"\x00"+q.Key] = op.Created.Add(s.keyTTL)
			enqueue(st, s.id, op, s.subscriptions, "operation.accepted")
			ops[i] = op
			mutations[i] = GroupMutation{StepID: q.StepID, Mutation: Mutation{ProjectID: q.ProjectID, OperationID: op.ID, Change: q.Change, Before: before, Desired: q.Inputs, Address: q.Address}}
		}
		fresh = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	if fresh {
		for _, op := range ops {
			if op.State == "running" {
				s.observeOperation(ctx, "operation.accepted", op)
			}
		}
		work, cancel := context.WithCancel(context.WithoutCancel(ctx))
		s.mu.Lock()
		for _, op := range ops {
			s.running[op.ID] = cancel
		}
		s.workers.Add(1)
		s.mu.Unlock()
		go s.runGroup(work, cancel, items, ops, mutations, tokens, independent)
	}
	public := make([]Operation, len(ops))
	for i, op := range ops {
		public[i] = s.publicOperation(op)
	}
	return map[string]any{"operations": public}, nil
}

func (s *Server) runGroup(ctx context.Context, cancel context.CancelFunc, items []params, ops []Operation, mutations []GroupMutation, tokens []LeaseToken, independent bool) {
	defer s.workers.Done()
	defer cancel()
	defer func() {
		s.mu.Lock()
		for _, op := range ops {
			delete(s.running, op.ID)
		}
		s.mu.Unlock()
	}()
	done := make(chan struct{})
	defer close(done)
	go func() {
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-t.C:
				if _, err := RenewLeases(context.WithoutCancel(ctx), s.store, tokens, time.Now(), 30*time.Second); err != nil {
					cancel()
					return
				}
			}
		}
	}()
	var results map[string]MutationResult
	var batchResults map[string]BatchResult
	var effectErr error
	func() {
		defer func() {
			if recover() != nil {
				effectErr = ErrUnknown
			}
		}()
		if independent {
			ready := make([]GroupMutation, 0, len(mutations))
			for i, m := range mutations {
				if ops[i].State == "running" {
					ready = append(ready, m)
				}
			}
			if len(ready) > 0 {
				batchResults = s.batchGroup.Apply(ctx, ready)
			}
		} else {
			results, effectErr = s.atomicGroup.Apply(ctx, mutations)
		}
	}()
	if effectErr == nil && !independent {
		for _, q := range items {
			result, ok := results[q.StepID]
			typ, _, _ := strings.Cut(q.Address, ".")
			if !ok || !validOutputs(s.types[typ].resource, result.Outputs) {
				effectErr = ErrUnknown
				break
			}
			if q.Change != Delete && result.Fields != nil && s.types[typ].resource.Validate(result.Fields) != nil {
				effectErr = ErrUnknown
				break
			}
		}
		if len(results) != len(items) {
			effectErr = ErrUnknown
		}
	}
	var completed []Operation
	commitErr := s.store.Update(context.WithoutCancel(ctx), func(st *State) error {
		valid := true
		if !independent {
			claimed := map[string]bool{}
			for _, q := range items {
				result := results[q.StepID]
				if !validIdentity(st, q, result) || result.ResourceKey != "" && claimed[result.ResourceKey] {
					valid = false
				}
				claimed[result.ResourceKey] = true
			}
		}
		for _, token := range tokens {
			if !validLease(st, token, time.Now()) {
				valid = false
			}
		}
		if !valid {
			effectErr = ErrUnknown
		}
		for i, q := range items {
			op := ops[i]
			if op.State != "running" {
				continue
			}
			itemErr := effectErr
			result := results[q.StepID]
			if independent && itemErr == nil {
				reply, ok := batchResults[q.StepID]
				if !ok {
					itemErr = ErrUnknown
				} else {
					result, itemErr = reply.Result, reply.Err
					typ, _, _ := strings.Cut(q.Address, ".")
					if itemErr == nil && (!validOutputs(s.types[typ].resource, result.Outputs) ||
						q.Change != Delete && result.Fields != nil && s.types[typ].resource.Validate(result.Fields) != nil) {
						itemErr = ErrUnknown
					}
				}
			}
			if itemErr == nil && !validIdentity(st, q, result) {
				itemErr = ErrUnknown
			}
			if itemErr != nil {
				op.State, op.Failure = "failed", publicCode(itemErr)
				if errors.Is(itemErr, ErrUnknown) {
					op.State, op.Failure = "unknown", "OUTCOME_UNKNOWN"
				}
				if errors.Is(itemErr, context.Canceled) {
					op.State, op.Failure = "cancelled", ""
				}
			} else {
				op.State = "succeeded"
				op.RollbackRef = result.RollbackRef
				k := bindingKey(q.ProjectID, q.Address)
				if q.Change == Delete {
					delete(st.Bindings, k)
				} else {
					fields := result.Fields
					if fields == nil {
						fields = q.Inputs
					}
					b := Binding{ProjectID: q.ProjectID, Address: q.Address, ResourceKey: id(), Revision: "1", Fields: fields, Baseline: fields,
						Outputs: result.Outputs, PreventDestroy: q.PreventDestroy, Dependencies: q.Dependencies}
					if old := mutations[i].Before; old != nil {
						b.ResourceKey, b.Revision = old.ResourceKey, nextRevision(old.Revision)
						if !q.ProtectSet {
							b.PreventDestroy = old.PreventDestroy
						}
						if q.Dependencies == nil {
							b.Dependencies = old.Dependencies
						}
					}
					applyIdentity(&b, result)
					st.Bindings[k], op.Result = b, &b
				}
			}
			op.Finished = time.Now().UTC()
			st.Operations[op.ID] = op
			completed = append(completed, op)
			delete(st.OperationLeases, op.ID)
			if terminal(op.State) {
				delete(st.Pending, op.ID)
			}
			kind := "operation.failed"
			if op.State == "unknown" {
				kind = "operation.unknown"
			}
			if op.State == "cancelled" {
				kind = "operation.cancelled"
			}
			if op.State == "succeeded" {
				kind = "resource." + map[Change]string{Create: "created", Update: "updated", Delete: "deleted"}[q.Change]
			}
			enqueue(st, s.id, op, s.subscriptions, kind)
		}
		for _, token := range tokens {
			if validLease(st, token, time.Now()) {
				l := st.Leases[token.Key]
				l.Expires = time.Time{}
				st.Leases[token.Key] = l
			}
		}
		return nil
	})
	if commitErr == nil {
		for _, op := range completed {
			s.observeOperation(ctx, "operation.completed", op)
		}
	}
}
