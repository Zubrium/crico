package sdk

import (
	"context"
	"time"
)

func terminal(s string) bool { return s == "succeeded" || s == "failed" || s == "cancelled" }

// Prune removes expired terminal statuses and keys independently. Unknown and
// active operations are retained until the product reconciles them.
func (s *Server) Prune(ctx context.Context, now time.Time) error {
	if s.store == nil {
		return ErrUnsupported
	}
	return s.store.Update(ctx, func(st *State) error { st.Init(); s.pruneState(st, now); return nil })
}
func (s *Server) pruneState(st *State, now time.Time) {
	for id, op := range st.Operations {
		if terminal(op.State) && !op.Finished.IsZero() && !op.Finished.Add(s.statusTTL).After(now) {
			st.IncompleteRuns[op.ProjectID+"\x00"+op.RunID] = true
			delete(st.Operations, id)
		}
	}
	for k, expires := range st.KeyExpires {
		if expires.After(now) {
			continue
		}
		op, exists := st.Operations[st.Keys[k]]
		if exists && !terminal(op.State) {
			continue
		}
		delete(st.Keys, k)
		delete(st.KeyExpires, k)
		delete(st.KeyIntents, k)
	}
}
