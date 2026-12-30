package sdk

import (
	"context"
	"errors"
	"time"
)

// Reconcile asks the product to establish the outcome of an interrupted
// operation. It never invokes a mutation handler again. A live lease blocks
// reconciliation, and an unconfirmed outcome keeps the operation unknown.
func (s *Server) Reconcile(ctx context.Context, operationID string) (Operation, error) {
	s.registryMu.RLock()
	defer s.registryMu.RUnlock()
	var op Operation
	if s.store == nil || operationID == "" {
		return op, ErrUnsupported
	}
	s.mu.Lock()
	_, live := s.running[operationID]
	s.mu.Unlock()
	if live {
		return op, ErrConflict
	}
	var pending Pending
	var token LeaseToken
	err := s.store.Update(ctx, func(st *State) error {
		st.Init()
		var ok bool
		op, ok = st.Operations[operationID]
		if !ok {
			return ErrConflict
		}
		if terminal(op.State) {
			return nil
		}
		pending, ok = st.Pending[operationID]
		if !ok {
			return ErrUnknown
		}
		if s.reconciler == nil && pending.Change != Move && pending.Change != BindingUpdate {
			return ErrUnsupported
		}
		address := pending.Address
		if pending.Change == Move || s.lockScope == "project" {
			address = ""
		}
		var err error
		token, err = acquire(st, LeaseRequest{Project: pending.Project, Resource: address, Owner: operationID}, time.Now(), 30*time.Second)
		if err != nil {
			return err
		}
		st.OperationLeases[operationID] = token
		op.State = "running"
		op.Failure = ""
		st.Operations[operationID] = op
		return nil
	})
	if err != nil {
		return Operation{}, err
	}
	if terminal(op.State) {
		return s.publicOperation(op), nil
	}
	p := params{ProjectID: pending.Project, Address: pending.Address, From: pending.From, ResourceKey: pending.ResourceKey, Change: pending.Change, Inputs: pending.Inputs, PreventDestroy: pending.PreventDestroy, ProtectSet: pending.ProtectSet, Dependencies: pending.Dependencies, SourceOperationID: pending.SourceOperationID, SourceChange: pending.SourceChange}
	var handler MutationHandler
	if pending.Change != Move && pending.Change != BindingUpdate {
		var outcome Reconciliation
		var err error
		func() {
			defer func() {
				if recover() != nil {
					err = ErrUnknown
				}
			}()
			outcome, err = s.reconciler(ctx, s.publicOperation(op), pending)
		}()
		var result MutationResult
		var outcomeErr error
		switch {
		case err != nil || outcome.State == "unknown":
			outcomeErr = ErrUnknown
		case outcome.State == "succeeded":
			result = outcome.Result
		case outcome.State == "cancelled":
			outcomeErr = context.Canceled
		case outcome.State == "failed":
			outcomeErr = errors.New("reconciled failure")
		default:
			outcomeErr = ErrUnknown
		}
		handler = func(context.Context, Mutation) (MutationResult, error) { return result, outcomeErr }
	}
	s.finish(context.WithoutCancel(ctx), p, op, pending.Before, handler, token)
	err = s.store.View(context.WithoutCancel(ctx), func(st State) error {
		var ok bool
		op, ok = st.Operations[operationID]
		if !ok {
			return ErrUnknown
		}
		return nil
	})
	return s.publicOperation(op), err
}
