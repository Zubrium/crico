// Package infrastructure provides optional SDK adapters.
package infrastructure

import (
	"context"
	"encoding/json"
	"github.com/Zubrium/crico/sdk/domain"
	"sync"
)

func cloneState(s domain.State) domain.State {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	var out domain.State
	if err = json.Unmarshal(b, &out); err != nil {
		panic(err)
	}
	return out
}

// MemoryStore is intended for tests and ephemeral development. Production
// products must supply durable transactional storage.
type MemoryStore struct {
	mu    sync.Mutex
	state domain.State
}

func (m *MemoryStore) View(ctx context.Context, f func(domain.State) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	return f(cloneState(m.state))
}
func (m *MemoryStore) Update(ctx context.Context, f func(*domain.State) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	// Copy on write keeps a failed transaction from changing the store.
	next := cloneState(m.state)
	next.Init()
	if err := f(&next); err != nil {
		return err
	}
	m.state = next
	return nil
}
