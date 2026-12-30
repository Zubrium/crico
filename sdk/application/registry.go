// Package sdk embeds Crico's configuration interface in a Go service.
package sdk

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Zubrium/crico/sdk/domain/schema"
	"sort"
	"strings"
)

type PlanRequest struct {
	ProjectID string
	Address   string
	Fields    map[string]any
	Before    *Binding
}
type Handlers struct {
	Validators                      []InputValidator
	Plan                            func(context.Context, PlanRequest) (Change, error)
	Read                            func(context.Context, Binding) (ReadResult, error)
	Adopt                           func(context.Context, AdoptRequest) (AdoptResult, error)
	Export                          func(context.Context, ExportRequest) (map[string]any, error)
	Create, Update, Delete, Replace MutationHandler
	ReplacementOrder                string
	Rollback                        map[Change]Compensator
	Preflight                       func(context.Context, PreflightRequest) error
}
type PreflightRequest struct {
	ProjectID, Address string
	Change             Change
	Fields             map[string]any
	Before             *Binding
}

// Compensators keep recovery data in the product. Plan must be read-only.
type Compensator struct {
	Plan  func(context.Context, CompensationRequest) (map[string]any, error)
	Apply func(context.Context, CompensationRequest) (MutationResult, error)
}
type CompensationRequest struct {
	OperationID string
	Source      Operation
	Current     *Binding
}
type AdoptRequest struct{ ProjectID, Address, ResourceKey, Revision string }
type ExportRequest struct{ ProjectID, Address, ResourceKey string }

// Adopt must verify ownership, existence and the source revision without
// modifying the product object.
type AdoptResult struct{ Fields, Outputs map[string]any }

// ReadResult describes the current product object. Missing objects must be
// reported explicitly. An error never proves that an object is absent.
type ReadResult struct {
	Exists   bool
	Fields   map[string]any
	Revision string
	Outputs  map[string]any
}
type registration struct {
	resource schema.Resource
	handlers Handlers
}

// Registry is built before NewServer takes a snapshot.
type Registry struct {
	events     map[string]schema.Event
	types      map[string]registration
	actions    map[string]actionRegistration
	functions  map[string]functionRegistration
	data       map[string]dataRegistration
	migrations []schema.Migration
}

func (r *Registry) RegisterMigration(m schema.Migration) error {
	if m.ID == "" || m.From == "" || m.To == "" || m.From == m.To || len(m.Renames) == 0 {
		return errors.New("invalid migration")
	}
	for _, old := range r.migrations {
		if old.ID == m.ID || old.From == m.From && old.To == m.To {
			return errors.New("duplicate migration")
		}
	}
	for typ, names := range m.Renames {
		if typ == "" || len(names) == 0 {
			return errors.New("invalid migration type")
		}
		seen := map[string]bool{}
		for from, to := range names {
			if from == "" || to == "" || from == to || seen[to] {
				return errors.New("invalid migration rename")
			}
			seen[to] = true
		}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	var copy schema.Migration
	if err = json.Unmarshal(b, &copy); err != nil {
		return err
	}
	r.migrations = append(r.migrations, copy)
	return nil
}

type DataHandler func(context.Context, DataRequest) (DataResult, error)
type DataRequest struct {
	ProjectID, Address string
	Arguments          map[string]any
}
type DataResult struct {
	Values   map[string]any
	Revision string
}
type dataRegistration struct {
	schema  schema.DataSource
	handler DataHandler
}

func (r *Registry) RegisterData(d schema.DataSource, h DataHandler) error {
	if d.Type == "" || strings.ContainsAny(d.Type, ".:") || d.Fields == nil || d.Outputs == nil || h == nil {
		return errors.New("invalid data source")
	}
	for _, f := range d.Fields {
		if f.Check() != nil || f.ContainsSensitive() || f.ContainsFile() {
			return errors.New("invalid data input")
		}
	}
	for _, f := range d.Outputs {
		if f.Check() != nil || f.ContainsFile() {
			return errors.New("invalid data output")
		}
	}
	if r.data == nil {
		r.data = map[string]dataRegistration{}
	}
	if _, ok := r.data[d.Type]; ok {
		return errors.New("duplicate data source")
	}
	b, err := json.Marshal(d)
	if err != nil {
		return err
	}
	var copy schema.DataSource
	if err = json.Unmarshal(b, &copy); err != nil {
		return err
	}
	r.data[d.Type] = dataRegistration{copy, h}
	return nil
}

type FunctionHandler func(context.Context, []any) (any, error)
type functionRegistration struct {
	schema  schema.Function
	handler FunctionHandler
}

// RegisterFunction registers a deterministic, side-effect-free computation.
// The product is responsible for keeping the handler free of external reads.
func (r *Registry) RegisterFunction(f schema.Function, h FunctionHandler) error {
	if f.Name == "" || strings.ContainsAny(f.Name, ".:") || h == nil || f.Result.Check() != nil || f.Result.ContainsSensitive() && (!f.Result.IsSensitive || f.Result.Type != "string" || f.Result.HasDefault) || f.Result.ContainsFile() {
		return errors.New("invalid function")
	}
	seen := map[string]bool{}
	for _, p := range f.Parameters {
		if p.Name == "" || seen[p.Name] || p.Field.Check() != nil || p.Field.ContainsSensitive() && (!p.Field.IsSensitive || p.Field.Type != "string" || p.Field.HasDefault || !f.Result.IsSensitive) || p.Field.ContainsFile() {
			return errors.New("invalid function parameter")
		}
		seen[p.Name] = true
	}
	if r.functions == nil {
		r.functions = map[string]functionRegistration{}
	}
	if _, ok := r.functions[f.Name]; ok {
		return errors.New("duplicate function")
	}
	b, err := json.Marshal(f)
	if err != nil {
		return err
	}
	var copy schema.Function
	if err = json.Unmarshal(b, &copy); err != nil {
		return err
	}
	r.functions[f.Name] = functionRegistration{copy, h}
	return nil
}

type ActionHandler func(context.Context, ActionRequest) error
type ActionRequest struct {
	ProjectID, Address, OperationID string
	Inputs                          map[string]any
}
type actionRegistration struct {
	schema  schema.Action
	handler ActionHandler
}

func (r *Registry) RegisterAction(a schema.Action, h ActionHandler) error {
	if a.Type == "" || strings.Contains(a.Type, ".") || a.Fields == nil || h == nil {
		return errors.New("invalid action registration")
	}
	for name, f := range a.Fields {
		if name == "" || name == "service" || f.ContainsSensitive() || f.ContainsFile() || f.Check() != nil {
			return errors.New("invalid action field")
		}
	}
	if r.actions == nil {
		r.actions = map[string]actionRegistration{}
	}
	if _, ok := r.actions[a.Type]; ok {
		return errors.New("duplicate action")
	}
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	var copyAction schema.Action
	if err = json.Unmarshal(b, &copyAction); err != nil {
		return err
	}
	r.actions[a.Type] = actionRegistration{copyAction, h}
	return nil
}

func (r *Registry) RegisterResource(s schema.Resource, h Handlers) error {
	if s.Fields == nil {
		return errors.New("missing resource fields")
	}
	var expandErr error
	s, expandErr = s.ExpandBlocks()
	if expandErr != nil {
		return expandErr
	}
	if s.Type == "" || s.Type == "action" || strings.Contains(s.Type, ".") || h.Plan == nil || s.Fields == nil {
		return errors.New("invalid registration")
	}
	if h.Replace != nil && h.ReplacementOrder != "create_before_delete" && h.ReplacementOrder != "delete_before_create" {
		return errors.New("replacement order required")
	}
	rollback := make(map[Change]Compensator, len(h.Rollback))
	for change, c := range h.Rollback {
		if (change != Create && change != Update && change != Delete) || c.Plan == nil || c.Apply == nil {
			return errors.New("invalid compensator")
		}
		rollback[change] = c
	}
	h.Rollback = rollback
	h.Validators = append([]InputValidator(nil), h.Validators...)
	if err := h.validateRules(registration{resource: s}); err != nil {
		return err
	}
	s.ValidatorPaths = nil
	for _, rule := range h.Validators {
		s.ValidatorPaths = append(s.ValidatorPaths, append([]string{}, rule.Paths...))
	}
	s.Preflight = h.Preflight != nil
	s.Operations, s.Rollback = nil, nil
	for _, item := range []struct {
		change  Change
		handler MutationHandler
	}{{Create, h.Create}, {Update, h.Update}, {Delete, h.Delete}, {Replace, h.Replace}} {
		if item.handler != nil {
			s.Operations = append(s.Operations, string(item.change))
		}
	}
	for change := range rollback {
		s.Rollback = append(s.Rollback, string(change))
	}
	sort.Strings(s.Rollback)
	s.ReplacementOrder = h.ReplacementOrder
	for name, f := range s.Fields {
		if f.Type != "file" && f.ContainsFile() {
			return errors.New("file inputs must be top-level fields")
		}
		if f.Type == "file" && (f.IsSensitive || f.HasDefault) {
			return errors.New("file inputs cannot be sensitive or have defaults")
		}
		if name == "" || name == "service" || f.ContainsSensitive() && (!f.IsSensitive || f.HasDefault) || f.Check() != nil {
			return errors.New("invalid field: " + s.Type + "." + name)
		}
	}
	for name, f := range s.Outputs {
		if name == "" || f.Check() != nil || f.ContainsFile() {
			return errors.New("invalid output: " + s.Type + "." + name)
		}
	}
	if r.types == nil {
		r.types = map[string]registration{}
	}
	if _, ok := r.types[s.Type]; ok {
		return errors.New("duplicate resource")
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	var copyResource schema.Resource
	if err = json.Unmarshal(b, &copyResource); err != nil {
		return err
	}
	r.types[s.Type] = registration{copyResource, h}
	return nil
}
