package sdk

import (
	"context"
	"strings"
)

// preflight checks readiness without reserving an operation or taking a lease.
func (s *Server) preflight(ctx context.Context, p params) (any, error) {
	switch p.Change {
	case Create, Update, Replace, BindingUpdate, Delete:
	default:
		return nil, rpcFault{-32602, "INVALID_PARAMS"}
	}
	typ, _, ok := strings.Cut(p.Address, ".")
	entry, found := s.types[typ]
	if !ok || !found || entry.handlers.Preflight == nil {
		return map[string]any{"state": "unchecked", "reason": "UNSUPPORTED"}, nil
	}
	switch p.Change {
	case Create, Update, Replace, BindingUpdate:
		p.Desired.Kind, p.Desired.Fields = "resource", p.Inputs
	case Delete:
		p.Desired.Kind = "delete"
	default:
		return map[string]any{"state": "unchecked", "reason": "UNSUPPORTED"}, nil
	}
	raw, err := s.plan(ctx, p)
	if err != nil {
		return nil, err
	}
	plan := raw.(map[string]any)
	if plan["change"] != p.Change || plan["resource_key"] != p.ResourceKey {
		return nil, ErrConflict
	}
	var rev *string
	if value, ok := plan["expected_revision"].(string); ok {
		rev = &value
	}
	if (rev == nil) != (p.Expected == nil) || rev != nil && *rev != *p.Expected {
		return nil, ErrConflict
	}
	var before *Binding
	if s.store != nil {
		err = s.store.View(ctx, func(st State) error {
			if b, ok := st.Bindings[bindingKey(p.ProjectID, p.Address)]; ok {
				before = &b
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if err = entry.handlers.Preflight(ctx, PreflightRequest{ProjectID: p.ProjectID, Address: p.Address, Change: p.Change, Fields: p.Inputs, Before: before}); err != nil {
		return nil, err
	}
	return map[string]any{"state": "passed"}, nil
}
