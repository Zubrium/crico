package sdk

import (
	"context"
	"strings"
)

// checkRollback verifies the original operation and current binding inside the
// same transaction used to reserve compensation. A reference grants no access.
func (s *Server) checkRollback(st *State, p params) (Operation, *Binding, error) {
	source, ok := st.Operations[p.SourceOperationID]
	if !ok || source.ProjectID != p.ProjectID || source.RunID != p.SourceRunID ||
		source.Address != p.Address || source.State != "succeeded" ||
		source.RollbackRef == "" || source.RollbackRef != p.RollbackRef {
		return Operation{}, nil, ErrUnsupported
	}
	typ, _, ok := strings.Cut(p.Address, ".")
	entry, registered := s.types[typ]
	if !ok || !registered || entry.handlers.Rollback[source.Change].Apply == nil {
		return Operation{}, nil, ErrUnsupported
	}
	if _, exists := st.Compensations[source.ID]; exists {
		return Operation{}, nil, ErrConflict
	}
	b, found := st.Bindings[bindingKey(p.ProjectID, p.Address)]
	if source.Change == Delete {
		if found || p.Expected != nil || p.ResourceKey != "" {
			return Operation{}, nil, ErrConflict
		}
		return source, nil, nil
	}
	if !found || source.Result == nil || b.ResourceKey != source.Result.ResourceKey ||
		b.Revision != source.Result.Revision || p.Expected == nil ||
		b.Revision != *p.Expected || b.ResourceKey != p.ResourceKey {
		return Operation{}, nil, ErrConflict
	}
	if source.Change == Create && b.PreventDestroy {
		return Operation{}, nil, ErrDenied
	}
	return source, &b, nil
}

func (s *Server) rollbackPlan(ctx context.Context, p params) (any, error) {
	if s.store == nil || p.SourceRunID == "" || p.SourceOperationID == "" || p.RollbackRef == "" {
		return nil, ErrUnsupported
	}
	var source Operation
	var current *Binding
	completed := false
	err := s.store.View(ctx, func(st State) error {
		// Derive the expected revision from the recorded result for planning.
		source = st.Operations[p.SourceOperationID]
		if source.ProjectID == p.ProjectID && source.RunID == p.SourceRunID && source.Address == p.Address && source.RollbackRef == p.RollbackRef && source.State == "succeeded" && strings.HasPrefix(st.Compensations[source.ID], "succeeded:") {
			completed = true
			return nil
		}
		if source.Result != nil {
			rev := source.Result.Revision
			p.Expected, p.ResourceKey = &rev, source.Result.ResourceKey
		}
		var err error
		source, current, err = s.checkRollback(&st, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	if completed {
		return map[string]any{"available": true, "change": "completed"}, nil
	}
	typ, _, _ := strings.Cut(p.Address, ".")
	diff, err := s.types[typ].handlers.Rollback[source.Change].Plan(ctx, CompensationRequest{Source: source, Current: current})
	if err != nil {
		return nil, err
	}
	var revision any
	key := ""
	if current != nil {
		revision, key = current.Revision, current.ResourceKey
	}
	return map[string]any{"available": true, "change": Rollback, "expected_revision": revision,
		"resource_key": key, "source_change": source.Change, "diff": diff}, nil
}
