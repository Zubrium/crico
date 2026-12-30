package sdk

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"sync"
	"time"
)

// Store is implemented by the product. Update must serialize callbacks and commit
// all changes atomically, or discard them if the callback returns an error.
// State must survive process restarts. Callbacks must not call Store recursively.
type Store interface {
	View(context.Context, func(State) error) error
	Update(context.Context, func(*State) error) error
}

type State struct {
	Events          map[string]Event
	Bindings        map[string]Binding
	Operations      map[string]Operation
	Keys            map[string]string
	KeyExpires      map[string]time.Time
	KeyIntents      map[string]string
	IncompleteRuns  map[string]bool
	Deliveries      map[string]Delivery
	Leases          map[string]Lease
	OperationLeases map[string]LeaseToken
	Pending         map[string]Pending
	Compensations   map[string]string
}
type Binding struct {
	ProjectID      string         `json:"project_id"`
	Address        string         `json:"address"`
	ResourceKey    string         `json:"resource_key"`
	Revision       string         `json:"revision"`
	Fields         map[string]any `json:"fields"`
	Outputs        map[string]any `json:"outputs,omitempty"`
	PreventDestroy bool           `json:"prevent_destroy"`
	Dependencies   []Ref          `json:"dependencies"`
	Baseline       map[string]any `json:"baseline"`
}
type Ref struct {
	ServiceID   string `json:"service_id"`
	ResourceKey string `json:"resource_key"`
}
type Operation struct {
	GroupID           string    `json:"group_id,omitempty"`
	ID                string    `json:"operation_id"`
	ProjectID         string    `json:"project_id"`
	RunID             string    `json:"run_id"`
	StepID            string    `json:"step_id"`
	Key               string    `json:"key"`
	Intent            string    `json:"intent"`
	State             string    `json:"state"`
	Result            *Binding  `json:"result,omitempty"`
	Failure           string    `json:"failure,omitempty"`
	RollbackRef       string    `json:"rollback_ref,omitempty"`
	AdoptKey          string    `json:"adopt_key,omitempty"`
	Created           time.Time `json:"created"`
	Finished          time.Time `json:"finished"`
	Phases            []Phase   `json:"phases,omitempty"`
	Address           string    `json:"address,omitempty"`
	Change            Change    `json:"change,omitempty"`
	SourceOperationID string    `json:"source_operation_id,omitempty"`
}
type Lease struct {
	Owner      string
	Generation uint64
	Expires    time.Time
}
type Delivery struct {
	Event      Event     `json:"event"`
	Subscriber string    `json:"subscriber_id"`
	Attempts   int       `json:"attempts"`
	Next       time.Time `json:"next_attempt"`
	State      string    `json:"state"`
	Generation uint64    `json:"generation"`
	Expires    time.Time `json:"lease_expires"`
}

func (s *State) Init() {
	if s.Events == nil {
		s.Events = map[string]Event{}
	}
	if s.Compensations == nil {
		s.Compensations = map[string]string{}
	}
	if s.Bindings == nil {
		s.Bindings = map[string]Binding{}
	}
	if s.Operations == nil {
		s.Operations = map[string]Operation{}
	}
	if s.Keys == nil {
		s.Keys = map[string]string{}
	}
	if s.KeyExpires == nil {
		s.KeyExpires = map[string]time.Time{}
	}
	if s.KeyIntents == nil {
		s.KeyIntents = map[string]string{}
	}
	if s.IncompleteRuns == nil {
		s.IncompleteRuns = map[string]bool{}
	}
	if s.Deliveries == nil {
		s.Deliveries = map[string]Delivery{}
	}
	if s.Leases == nil {
		s.Leases = map[string]Lease{}
	}
	if s.OperationLeases == nil {
		s.OperationLeases = map[string]LeaseToken{}
	}
	if s.Pending == nil {
		s.Pending = map[string]Pending{}
	}
}

// Pending is the durable intent supplied to a product reconciler after a crash.
type Pending struct {
	Project, Address, From, ResourceKey string
	Change                              Change
	Inputs                              map[string]any
	Before                              *Binding
	PreventDestroy, ProtectSet          bool
	Dependencies                        []Ref
	SourceOperationID                   string
	SourceChange                        Change
}
type Reconciliation struct {
	// State must be succeeded, failed, cancelled or unknown.
	State  string
	Result MutationResult
}
type Reconciler func(context.Context, Operation, Pending) (Reconciliation, error)

func id() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func bindingKey(project, address string) string { return project + "\x00" + address }
func nextRevision(rev string) string {
	n, _ := strconv.ParseUint(rev, 10, 64)
	return strconv.FormatUint(n+1, 10)
}

var (
	ErrConflict    = errors.New("REVISION_CONFLICT")
	ErrDenied      = errors.New("ACCESS_DENIED")
	ErrUnsupported = errors.New("UNSUPPORTED")
	ErrUnknown     = errors.New("OUTCOME_UNKNOWN")
)

type Mutation struct {
	Files       map[string]Upload
	OperationID string
	Change      Change
	Before      *Binding
	Desired     map[string]any
	Address     string
}
type MutationResult struct {
	Fields      map[string]any
	Outputs     map[string]any
	RollbackRef string
	Phases      []Phase
}
type Phase struct {
	ID     string `json:"phase_id"`
	Change Change `json:"change"`
	State  string `json:"state"`
}

// Mutate performs the product effect. An error must mean no effect was committed;
// use ErrUnknown for an ambiguous outcome. The product must reconcile by OperationID.
type MutationHandler func(context.Context, Mutation) (MutationResult, error)

func same(a, b any) bool        { return reflect.DeepEqual(a, b) }
func failure(code string) error { return fmt.Errorf("%s", code) }

// MemoryStore is intended for tests and ephemeral development. Production
// products must supply durable transactional storage.
type MemoryStore struct {
	mu    sync.Mutex
	state State
}

func (m *MemoryStore) View(ctx context.Context, f func(State) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	return f(cloneState(m.state))
}
func (m *MemoryStore) Update(ctx context.Context, f func(*State) error) error {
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
