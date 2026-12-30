package sdk

import (
	"context"
	"errors"
	"maps"
	"time"

	"github.com/Zubrium/crico/sdk/domain/schema"
)

// UpdateRegistry publishes a complete new schema version. Existing requests
// finish on the old snapshot. Active or unknown operations prevent publication.
// Build the registry separately and do not mutate it during this call.
func (s *Server) UpdateRegistry(ctx context.Context, version string, registry *Registry) error {
	s.registryMu.Lock()
	defer s.registryMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if version == "" || version == s.version || registry == nil {
		return errors.New("a new schema version and registry are required")
	}
	_, err := NewServer(Config{
		ServiceID: s.id, SchemaVersion: version, Registry: registry, Access: s.access, Store: s.store,
		StatusTTL: s.statusTTL, KeyTTL: s.keyTTL, Subscriptions: s.subscriptions, Reconciler: s.reconciler,
		MaxParallelism: s.maxParallelism, CursorKey: s.cursorKey, PageSize: s.pageSize,
		SecretKey: s.secretKey, LockScope: s.lockScope, Files: s.files, UploadKey: s.uploadKey,
		MaxFileSize: s.maxFileSize, AtomicGroup: s.atomicGroup, BatchGroup: s.batchGroup,
	})
	if err != nil {
		return err
	}
	if err = s.store.Update(ctx, func(st *State) error {
		st.Init()
		for _, op := range st.Operations {
			if op.State == "running" || op.State == "cancel_requested" || op.State == "unknown" {
				return ErrConflict
			}
		}
		e := Event{ID: eventIdentity("schema", s.id, version), Type: "schema.updated", Version: "1",
			At: time.Now().UTC(), ServiceID: s.id, Payload: map[string]any{"schema_version": version}}
		deliver(st, e, s.subscriptions)
		return nil
	}); err != nil {
		return err
	}
	s.types, s.actions = maps.Clone(registry.types), maps.Clone(registry.actions)
	s.functions, s.data = maps.Clone(registry.functions), maps.Clone(registry.data)
	s.events = maps.Clone(registry.events)
	s.migrations = append([]schema.Migration(nil), registry.migrations...)
	s.version = version
	return nil
}
