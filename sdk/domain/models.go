// Package domain contains Crico resource and operation models.
package domain

import (
	"context"
	"time"
)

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
	FailureDetails    *ErrorDetails `json:"failure_details,omitempty"`
	GroupID           string        `json:"group_id,omitempty"`
	ID                string        `json:"operation_id"`
	ProjectID         string        `json:"project_id"`
	RunID             string        `json:"run_id"`
	StepID            string        `json:"step_id"`
	Key               string        `json:"key"`
	Intent            string        `json:"intent"`
	State             string        `json:"state"`
	Result            *Binding      `json:"result,omitempty"`
	Failure           string        `json:"failure,omitempty"`
	RollbackRef       string        `json:"rollback_ref,omitempty"`
	AdoptKey          string        `json:"adopt_key,omitempty"`
	Created           time.Time     `json:"created"`
	Finished          time.Time     `json:"finished"`
	Phases            []Phase       `json:"phases,omitempty"`
	Address           string        `json:"address,omitempty"`
	Change            Change        `json:"change,omitempty"`
	SourceOperationID string        `json:"source_operation_id,omitempty"`
}
type Lease struct {
	Owner      string
	Generation uint64
	Expires    time.Time
}
type Delivery struct {
	Failure    string    `json:"failure,omitempty"`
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

type Mutation struct {
	ProjectID   string
	Files       map[string]Upload
	OperationID string
	Change      Change
	Before      *Binding
	Desired     map[string]any
	Address     string
}
type MutationResult struct {
	// Product-owned opaque identity and revision. Empty values use SDK defaults.
	ResourceKey, Revision string
	Fields                map[string]any
	Outputs               map[string]any
	RollbackRef           string
	Phases                []Phase
}
type Phase struct {
	ResourceKey string `json:"resource_key,omitempty"`
	ID          string `json:"phase_id"`
	Change      Change `json:"change"`
	State       string `json:"state"`
}

type Change string

const (
	Create        Change = "create"
	Noop          Change = "noop"
	Update        Change = "update"
	Delete        Change = "delete"
	Move          Change = "move"
	Replace       Change = "replace"
	Action        Change = "action"
	Rollback      Change = "rollback"
	BindingUpdate Change = "binding_update"
	Adopt         Change = "adopt"
)

type Event struct {
	Payload     map[string]any `json:"payload,omitempty"`
	ID          string         `json:"event_id"`
	Type        string         `json:"event_type"`
	Version     string         `json:"event_version"`
	At          time.Time      `json:"occurred_at"`
	ServiceID   string         `json:"service_id"`
	ProjectID   string         `json:"project_id,omitempty"`
	RunID       string         `json:"run_id,omitempty"`
	StepID      string         `json:"step_id,omitempty"`
	OperationID string         `json:"operation_id,omitempty"`
	Address     string         `json:"address,omitempty"`
}
type Upload struct {
	ServiceID string `json:"service_id"`
	ProjectID string `json:"project_id"`
	Address   string `json:"address"`
	RunID     string `json:"run_id"`
	StepID    string `json:"step_id"`
	Key       string `json:"idempotency_key"`
	Field     string `json:"field"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
}

type ErrorDetails struct {
	Code           string            `json:"code"`
	Category       string            `json:"category"`
	Retryable      bool              `json:"retryable"`
	Recommendation string            `json:"recommendation"`
	Context        map[string]string `json:"context,omitempty"`
}

type LeaseToken struct {
	Key, Owner string
	Generation uint64
	Expires    time.Time
}
