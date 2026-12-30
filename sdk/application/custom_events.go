package sdk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/Zubrium/crico/sdk/domain/schema"
)

var eventName = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)

func (r *Registry) RegisterEvent(e schema.Event) error {
	if !eventName.MatchString(e.Type) || e.Version == "" || strings.ContainsRune(e.Version, '\x00') || e.Fields == nil {
		return errors.New("invalid event schema")
	}
	for _, prefix := range []string{"resource.", "operation.", "action.", "rollback.", "schema."} {
		if strings.HasPrefix(e.Type, prefix) {
			return errors.New("reserved event type")
		}
	}
	for name, field := range e.Fields {
		if name == "" || field.Check() != nil || field.ContainsSensitive() || field.ContainsFile() {
			return errors.New("invalid event field")
		}
	}
	key := e.Type + "\x00" + e.Version
	if _, ok := r.events[key]; ok {
		return errors.New("duplicate event version")
	}
	raw, err := json.Marshal(e)
	if err != nil {
		return err
	}
	var copy schema.Event
	if err = json.Unmarshal(raw, &copy); err != nil {
		return err
	}
	if r.events == nil {
		r.events = map[string]schema.Event{}
	}
	r.events[key] = copy
	return nil
}

func eventIdentity(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

// PublishEvent queues a product event once. The caller supplies a stable ID
// for the business event and must reuse it when retrying the same publication.
func (s *Server) PublishEvent(ctx context.Context, project, eventID, typ, version string, payload map[string]any) (Event, error) {
	s.registryMu.RLock()
	defer s.registryMu.RUnlock()
	var out Event
	def, ok := s.events[typ+"\x00"+version]
	if !ok || project == "" || eventID == "" || strings.ContainsRune(project, '\x00') ||
		(schema.Resource{Fields: def.Fields}).Validate(payload) != nil {
		return out, ErrConflict
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return out, ErrConflict
	}
	var normalized map[string]any
	if json.Unmarshal(raw, &normalized) != nil {
		return out, ErrConflict
	}
	key := eventIdentity("product", s.id, project, eventID)
	err = s.store.Update(ctx, func(st *State) error {
		st.Init()
		if old, exists := st.Events[key]; exists {
			if old.Type != typ || old.Version != version || !same(old.Payload, normalized) {
				return ErrConflict
			}
			out = old
			return nil
		}
		out = Event{ID: key, Type: typ, Version: version, At: time.Now().UTC(), ServiceID: s.id, ProjectID: project, Payload: normalized}
		st.Events[key] = out
		deliver(st, out, s.subscriptions)
		return nil
	})
	return out, err
}
