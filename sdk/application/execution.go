package sdk

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Zubrium/crico/sdk/domain/schema"
	"sort"
	"strings"
	"time"
)

func publicCode(err error) string {
	if err != nil {
		switch err.Error() {
		case "KEY_CONFLICT", "PLAN_FAILED", "INVALID_PARAMS":
			return err.Error()
		}
	}
	for _, e := range []error{ErrConflict, ErrDenied, ErrUnsupported, ErrUnknown} {
		if errors.Is(err, e) {
			return e.Error()
		}
	}
	return "EXECUTION_FAILED"
}
func (s *Server) projectCall(ctx context.Context, method string, p params) (any, error) {
	if method == "changes.apply_group" || method == "changes.apply_batch" {
		return s.applyGroup(ctx, p, method == "changes.apply_batch")
	}
	if method == "changes.prepare" {
		return s.prepareFiles(p)
	}
	if method == "secrets.bind" {
		return s.bindSecrets(p)
	}
	if method == "migrations.list" {
		if p.FromVersion == "" || p.ToVersion == "" || p.ToVersion != s.version {
			return nil, ErrUnsupported
		}
		return map[string]any{"migrations": s.migrations}, nil
	}
	if method == "changes.preflight" {
		return s.preflight(ctx, p)
	}
	if method == "rollback.plan" {
		return s.rollbackPlan(ctx, p)
	}
	if method == "data.read" {
		d, ok := s.data[p.Type]
		if !ok || p.Address == "" {
			return nil, ErrUnsupported
		}
		args, err := (schema.Resource{Fields: d.schema.Fields}).Normalize(p.Arguments)
		if err != nil {
			return nil, ErrConflict
		}
		result, err := d.handler(ctx, DataRequest{ProjectID: p.ProjectID, Address: p.Address, Arguments: args})
		if err != nil {
			return nil, err
		}
		if (schema.Resource{Fields: d.schema.Outputs}).Validate(result.Values) != nil {
			return nil, ErrConflict
		}
		values := map[string]any{}
		paths := []string{}
		for name, value := range result.Values {
			if d.schema.Outputs[name].ContainsSensitive() {
				paths = append(paths, name)
				if p.RecipientServiceID != "" && p.Name == name {
					values[name] = value
				}
			} else {
				values[name] = value
			}
		}
		sort.Strings(paths)
		return map[string]any{"values": values, "sensitive_paths": paths, "revision": result.Revision}, nil
	}
	if method == "changes.plan" {
		return s.plan(ctx, p)
	}
	if method == "functions.call" {
		f, ok := s.functions[p.Name]
		if !ok || len(p.Args) != len(f.schema.Parameters) || f.schema.Result.ContainsSensitive() && p.RecipientServiceID == "" {
			return nil, ErrUnsupported
		}
		for i, arg := range p.Args {
			if f.schema.Parameters[i].Field.Validate(arg, f.schema.Parameters[i].Name) != nil {
				return nil, ErrConflict
			}
		}
		value, err := f.handler(ctx, p.Args)
		if err != nil {
			return nil, ErrConflict
		}
		if f.schema.Result.Validate(value, "result") != nil {
			return nil, ErrConflict
		}
		return map[string]any{"value": value, "type": f.schema.Result.Type}, nil
	}
	if s.store == nil {
		return nil, ErrUnsupported
	}
	if method == "resources.export" {
		typ, _, ok := strings.Cut(p.Address, ".")
		entry, found := s.types[typ]
		if !ok || !found || entry.handlers.Export == nil || p.ResourceKey == "" {
			return nil, ErrUnsupported
		}
		for _, field := range entry.resource.Fields {
			if field.ContainsSensitive() {
				return nil, ErrUnsupported
			}
		}
		fields, err := entry.handlers.Export(ctx, ExportRequest{p.ProjectID, p.Address, p.ResourceKey})
		if err != nil {
			return nil, err
		}
		if entry.resource.Validate(fields) != nil {
			return nil, ErrConflict
		}
		return map[string]any{"fields": fields}, nil
	}
	if method == "changes.apply" || method == "resources.adopt" {
		return s.apply(ctx, method, p)
	}
	if method == "operations.cancel" {
		return s.cancel(ctx, p)
	}
	if method == "events.dead_letters" || method == "events.redrive" {
		return s.eventCall(ctx, method, p)
	}
	if method == "operations.status" || method == "operations.list" {
		if err := s.Prune(ctx, time.Now()); err != nil {
			return nil, err
		}
	}
	var result any
	err := s.store.View(ctx, func(st State) error {
		st.Init()
		switch method {
		case "resources.list":
			items := []Binding{}
			for _, b := range st.Bindings {
				if b.ProjectID == p.ProjectID {
					items = append(items, s.publicBinding(b))
				}
			}
			sort.Slice(items, func(i, j int) bool { return items[i].Address < items[j].Address })
			var err error
			result, err = page(s, method, p, items)
			return err
		case "resources.read", "resources.drift", "outputs.read":
			for _, b := range st.Bindings {
				if b.ProjectID == p.ProjectID && b.ResourceKey == p.ResourceKey {
					if p.Revision != nil && *p.Revision != b.Revision {
						return ErrConflict
					}
					result = b
					return nil
				}
			}
			return ErrConflict
		case "operations.status":
			if (p.OperationID == "") == (p.Key == "") {
				return ErrConflict
			}
			op, ok := st.Operations[p.OperationID]
			if p.OperationID == "" {
				op, ok = st.Operations[st.Keys[p.ProjectID+"\x00"+p.Key]]
			}
			if !ok || op.ProjectID != p.ProjectID {
				if p.Key != "" && st.Keys[p.ProjectID+"\x00"+p.Key] != "" {
					return ErrUnknown
				}
				return ErrConflict
			}
			result = s.publicOperation(op)
		case "operations.list":
			if p.RunID == "" {
				return ErrConflict
			}
			items := []Operation{}
			for _, op := range st.Operations {
				if op.ProjectID == p.ProjectID && op.RunID == p.RunID {
					items = append(items, s.publicOperation(op))
				}
			}
			sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
			resultPage, err := page(s, method, p, items)
			if err != nil {
				return err
			}
			resultPage["complete"] = !st.IncompleteRuns[p.ProjectID+"\x00"+p.RunID]
			result = resultPage
		default:
			return ErrUnsupported
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if method == "resources.read" || method == "resources.drift" || method == "outputs.read" {
		b := result.(Binding)
		current, err := s.read(ctx, b)
		if err != nil {
			return nil, err
		}
		switch method {
		case "resources.read":
			if !current.Exists {
				return map[string]any{"exists": false}, nil
			}
			b.Fields = s.withoutSecrets(b.Address, current.Fields)
			return s.publicBinding(b), nil
		case "resources.drift":
			if b.Baseline == nil {
				return nil, ErrUnknown
			}
			paths := []string{}
			state := "unchanged"
			if !current.Exists {
				state = "missing"
			} else {
				current.Fields = s.withoutSecrets(b.Address, current.Fields)
				for k, v := range b.Baseline {
					if !same(v, current.Fields[k]) {
						paths = append(paths, k)
					}
				}
				for k := range current.Fields {
					if _, ok := b.Baseline[k]; !ok {
						paths = append(paths, k)
					}
				}
				if len(paths) > 0 {
					state = "modified"
				}
			}
			sort.Strings(paths)
			var revision any
			if current.Exists {
				revision = current.Revision
			}
			return map[string]any{"state": state, "baseline_revision": b.Revision, "current_revision": revision, "changed_paths": paths}, nil
		case "outputs.read":
			if !current.Exists || p.Name == "" {
				return nil, ErrConflict
			}
			typ, _, _ := strings.Cut(b.Address, ".")
			def, declared := s.types[typ].resource.Outputs[p.Name]
			if !declared || def.ContainsSensitive() && p.RecipientServiceID == "" {
				return nil, ErrDenied
			}
			v, ok := current.Outputs[p.Name]
			if !ok {
				return nil, ErrUnsupported
			}
			if def.Validate(v, p.Name) != nil {
				return nil, ErrConflict
			}
			return map[string]any{"value": v, "type": def.Type, "sensitive": def.ContainsSensitive()}, nil
		}
	}
	return result, nil
}
func (s *Server) read(ctx context.Context, b Binding) (ReadResult, error) {
	typ, _, ok := strings.Cut(b.Address, ".")
	if !ok {
		return ReadResult{}, ErrConflict
	}
	entry, ok := s.types[typ]
	if !ok {
		return ReadResult{}, ErrUnsupported
	}
	if entry.handlers.Read == nil {
		return ReadResult{Exists: true, Fields: b.Fields, Outputs: b.Outputs, Revision: b.Revision}, nil
	}
	return entry.handlers.Read(ctx, b)
}
func (s *Server) plan(ctx context.Context, p params) (any, error) {
	if p.Desired.Kind == "action" {
		parts := strings.SplitN(p.Address, ".", 3)
		if len(parts) != 3 || parts[0] != "action" || parts[2] == "" {
			return nil, ErrConflict
		}
		a, ok := s.actions[parts[1]]
		if !ok || a.schema.Validate(p.Desired.Fields) != nil {
			return nil, ErrUnsupported
		}
		return map[string]any{"change": Action, "expected_revision": nil, "resource_key": "", "prevent_destroy": false, "diff": map[string]any{"arguments": p.Desired.Fields}}, nil
	}
	typ, name, ok := strings.Cut(p.Address, ".")
	entry, exists := s.types[typ]
	if !ok || name == "" || !exists {
		return nil, failure("INVALID_PARAMS")
	}
	if p.Desired.Kind == "move" {
		if s.store == nil || p.Desired.From == "" || p.Desired.From == p.Address {
			return nil, ErrConflict
		}
		srcType, _, ok := strings.Cut(p.Desired.From, ".")
		if !ok || srcType != typ {
			return nil, ErrUnsupported
		}
		var source Binding
		err := s.store.View(ctx, func(st State) error {
			var found bool
			source, found = st.Bindings[bindingKey(p.ProjectID, p.Desired.From)]
			if !found {
				return ErrConflict
			}
			if _, exists := st.Bindings[bindingKey(p.ProjectID, p.Address)]; exists {
				return ErrConflict
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		return map[string]any{"change": Move, "expected_revision": source.Revision, "resource_key": source.ResourceKey, "prevent_destroy": source.PreventDestroy}, nil
	}
	if p.Desired.Kind == "adopt" {
		if s.store == nil || entry.handlers.Adopt == nil || p.ResourceKey == "" || p.Revision == nil || *p.Revision == "" {
			return nil, ErrUnsupported
		}
		if err := s.checkAdoptBinding(ctx, p); err != nil {
			return nil, err
		}
		result, err := entry.handlers.Adopt(ctx, AdoptRequest{p.ProjectID, p.Address, p.ResourceKey, *p.Revision})
		if err != nil {
			return nil, err
		}
		if entry.resource.Validate(result.Fields) != nil {
			return nil, ErrConflict
		}
		return map[string]any{"change": Adopt, "expected_revision": p.Revision, "resource_key": p.ResourceKey, "prevent_destroy": p.PreventDestroy}, nil
	}
	var before *Binding
	if s.store != nil {
		err := s.store.View(ctx, func(st State) error {
			if b, ok := st.Bindings[bindingKey(p.ProjectID, p.Address)]; ok {
				before = &b
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if p.Desired.Kind == "delete" {
		if before == nil || before.PreventDestroy {
			return nil, ErrDenied
		}
		if entry.handlers.Delete == nil {
			return nil, ErrUnsupported
		}
		return map[string]any{"change": Delete, "expected_revision": before.Revision, "resource_key": before.ResourceKey, "diff": map[string]any{}, "outputs": map[string]any{}, "secret_bindings": []string{}}, nil
	}
	if p.Desired.Kind != "resource" {
		return nil, ErrConflict
	}
	normalized, err := entry.resource.Normalize(p.Desired.Fields)
	if err != nil {
		return nil, ErrConflict
	}
	p.Desired.Fields = normalized
	var current *Binding
	if before != nil {
		observed, err := s.read(ctx, *before)
		if err != nil {
			return nil, err
		}
		if !observed.Exists {
			return nil, ErrConflict
		}
		copy := *before
		copy.Fields = observed.Fields
		current = &copy
		for _, name := range p.IgnoreChanges {
			if _, ok := entry.resource.Fields[name]; !ok {
				return nil, ErrConflict
			}
			if v, ok := observed.Fields[name]; ok {
				p.Desired.Fields[name] = v
			} else {
				delete(p.Desired.Fields, name)
			}
		}
	}
	for _, name := range p.IgnoreChanges {
		if _, ok := entry.resource.Fields[name]; !ok {
			return nil, ErrConflict
		}
	}
	if err := entry.checkInputs(p.Address, p.Desired.Fields, nil); err != nil {
		return nil, err
	}
	change, err := entry.handlers.Plan(ctx, PlanRequest{ProjectID: p.ProjectID, Address: p.Address, Fields: p.Desired.Fields, Before: current})
	if err != nil {
		return nil, failure("PLAN_FAILED")
	}
	var rev any
	key := ""
	protect := p.PreventDestroy
	if before != nil {
		rev = before.Revision
		key = before.ResourceKey
		if !p.ProtectSet {
			protect = before.PreventDestroy
		}
		if same(current.Fields, p.Desired.Fields) {
			change = Noop
			if protect != before.PreventDestroy || p.Dependencies != nil && !sameRefs(p.Dependencies, before.Dependencies) {
				change = BindingUpdate
			}
		} else {
			for name, f := range entry.resource.Fields {
				if f.Replace && !same(current.Fields[name], p.Desired.Fields[name]) {
					change = Replace
				}
			}
			if change == Replace {
				if before.PreventDestroy || protect {
					return nil, ErrDenied
				}
				if entry.handlers.Replace == nil {
					return nil, ErrUnsupported
				}
			} else {
				change = Update
			}
		}
	} else if change != Create && change != Noop {
		return nil, ErrUnsupported
	}
	if s.store != nil && (change == Create && entry.handlers.Create == nil || change == Update && entry.handlers.Update == nil) {
		return nil, ErrUnsupported
	}
	var publicBefore *Binding
	if before != nil {
		b := s.publicBinding(*before)
		publicBefore = &b
	}
	safe := safeFields(entry.resource, p.Desired.Fields)
	result := map[string]any{"change": change, "expected_revision": rev, "resource_key": key, "prevent_destroy": protect, "effective_fields": safe, "diff": map[string]any{"before": publicBefore, "after": safe}, "outputs": map[string]any{}, "secret_bindings": []string{}}
	if change == Replace {
		result["replacement_order"] = entry.handlers.ReplacementOrder
	}
	return result, nil
}
func intentHash(p params) string {
	b, _ := json.Marshal(struct {
		Address                                 string
		Change                                  Change
		Key                                     string
		Revision                                *string
		Inputs                                  map[string]any
		Protect                                 bool
		Dependencies                            []Ref
		From                                    string
		SourceRevision                          *string
		SourceRun, SourceOperation, RollbackRef string
	}{p.Address, p.Change, p.ResourceKey, p.Expected, p.Inputs, p.PreventDestroy, p.Dependencies, p.From, p.Revision, p.SourceRunID, p.SourceOperationID, p.RollbackRef})
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func (s *Server) hashIntent(p params) string {
	hash := intentHash(p)
	if len(s.secretKey) > 0 {
		mac := hmac.New(sha256.New, s.secretKey)
		_, _ = mac.Write([]byte(hash))
		hash = fmt.Sprintf("%x", mac.Sum(nil))
	}
	return hash
}
func (s *Server) apply(ctx context.Context, method string, p params) (any, error) {
	if p.RunID == "" || p.StepID == "" || p.Key == "" || p.Address == "" {
		return nil, ErrConflict
	}
	typ, _, ok := strings.Cut(p.Address, ".")
	entry, exists := s.types[typ]
	var action actionRegistration
	if p.Change == Action {
		parts := strings.SplitN(p.Address, ".", 3)
		if len(parts) != 3 || parts[0] != "action" || parts[2] == "" {
			return nil, ErrConflict
		}
		action, exists = s.actions[parts[1]]
	}
	if !ok || !exists {
		return nil, ErrUnsupported
	}
	var handler MutationHandler
	var source Operation
	if method == "resources.adopt" {
		p.Change = Adopt
	}
	switch p.Change {
	case Create:
		handler = entry.handlers.Create
	case Update:
		handler = entry.handlers.Update
	case Delete:
		handler = entry.handlers.Delete
	case Replace:
		handler = entry.handlers.Replace
	case BindingUpdate:
		// Metadata changes do not invoke a product mutation.
	case Move:
		// Moving a binding does not change the product object.
	case Rollback:
		handler = func(ctx context.Context, m Mutation) (MutationResult, error) {
			return entry.handlers.Rollback[p.SourceChange].Apply(ctx, CompensationRequest{OperationID: m.OperationID, Source: source, Current: m.Before})
		}
	case Adopt:
		if method != "resources.adopt" || entry.handlers.Adopt == nil || p.ResourceKey == "" || p.Revision == nil || *p.Revision == "" {
			return nil, ErrUnsupported
		}
		handler = func(ctx context.Context, _ Mutation) (MutationResult, error) {
			v, err := entry.handlers.Adopt(ctx, AdoptRequest{p.ProjectID, p.Address, p.ResourceKey, *p.Revision})
			return MutationResult{Fields: v.Fields, Outputs: v.Outputs, Revision: *p.Revision}, err
		}
	case Action:
		var err error
		p.Inputs, err = (schema.Resource{Fields: action.schema.Fields}).Normalize(p.Inputs)
		if err != nil {
			return nil, ErrConflict
		}
		handler = func(ctx context.Context, m Mutation) (MutationResult, error) {
			return MutationResult{}, action.handler(ctx, ActionRequest{ProjectID: p.ProjectID, Address: p.Address, OperationID: m.OperationID, Inputs: p.Inputs})
		}
	default:
		return nil, ErrUnsupported
	}
	if (handler == nil && p.Change != BindingUpdate && p.Change != Move) || method != "changes.apply" && method != "resources.adopt" {
		return nil, ErrUnsupported
	}
	if p.Change != Delete && p.Change != BindingUpdate && p.Change != Move && p.Change != Adopt && p.Change != Action && p.Change != Rollback && entry.resource.Validate(p.Inputs) != nil {
		return nil, ErrConflict
	}
	if p.Change == Create || p.Change == Update || p.Change == Replace {
		var err error
		p.Inputs, err = entry.resource.Normalize(p.Inputs)
		if err != nil {
			return nil, ErrConflict
		}
		if err := entry.checkInputs(p.Address, p.Inputs, nil); err != nil {
			return nil, err
		}
		if err := s.checkSecretBindings(p.Address, p.ProjectID, p.Inputs, p.SecretBindings); err != nil {
			return nil, err
		}
		if _, err := s.stagedFiles(ctx, p); err != nil {
			return nil, err
		}
	}
	hash := s.hashIntent(p)
	var op Operation
	var before *Binding
	var lease LeaseToken
	fresh := false
	err := s.store.Update(ctx, func(st *State) error {
		st.Init()
		s.pruneState(st, time.Now())
		key := p.ProjectID + "\x00" + p.Key
		if old, ok := st.Keys[key]; ok {
			if intent := st.KeyIntents[key]; intent != "" && intent != p.Address+"\x00"+hash {
				return failure("KEY_CONFLICT")
			}
			if _, ok := st.Operations[old]; !ok {
				return ErrUnknown
			}
			op = st.Operations[old]
			if op.Intent != p.Address+"\x00"+hash {
				return failure("KEY_CONFLICT")
			}
			return nil
		}
		active := 0
		for _, existing := range st.Operations {
			if existing.State == "running" || existing.State == "cancel_requested" {
				active++
			}
		}
		if active >= s.maxParallelism {
			return ErrConflict
		}
		k := bindingKey(p.ProjectID, p.Address)
		if p.Change == Move {
			srcType, _, valid := strings.Cut(p.From, ".")
			if !valid || srcType != typ || p.From == p.Address {
				return ErrConflict
			}
			if _, exists := st.Bindings[k]; exists {
				return ErrConflict
			}
			k = bindingKey(p.ProjectID, p.From)
		}
		b, found := st.Bindings[k]
		if p.Change == Rollback {
			var err error
			source, before, err = s.checkRollback(st, p)
			if err != nil {
				return err
			}
			p.SourceChange = source.Change
			st.Compensations[source.ID] = "reserved"
		} else if p.Change == Action {
			// Actions have an execution identity and no resource binding.
		} else if p.Change == Adopt {
			if found {
				return ErrConflict
			}
			for _, other := range st.Bindings {
				if other.ResourceKey == p.ResourceKey {
					return ErrConflict
				}
			}
			for _, other := range st.Operations {
				if other.AdoptKey == p.ResourceKey && (other.State == "running" || other.State == "cancel_requested" || other.State == "unknown") {
					return ErrConflict
				}
			}
		} else if p.Change == Create {
			if found || p.Expected != nil {
				return ErrConflict
			}
		} else {
			if !found || p.Expected == nil || b.Revision != *p.Expected || p.ResourceKey != b.ResourceKey {
				return ErrConflict
			}
			if p.Change == BindingUpdate && ((!p.ProtectSet || p.PreventDestroy == b.PreventDestroy) && (p.Dependencies == nil || sameRefs(p.Dependencies, b.Dependencies))) {
				return ErrConflict
			}
			if p.Change == Delete && b.PreventDestroy {
				return ErrDenied
			}
			if p.Change == Replace && (b.PreventDestroy || p.PreventDestroy) {
				return ErrDenied
			}
			if p.Change == Update || p.Change == Replace {
				for name, f := range entry.resource.Fields {
					if f.Replace && !same(b.Fields[name], p.Inputs[name]) && p.Change != Replace {
						return ErrConflict
					}
				}
			}
			before = &b
		}
		// A running operation reserves the address even before the product effect.
		for _, other := range st.Operations {
			if other.ProjectID == p.ProjectID && (other.State == "running" || other.State == "cancel_requested" || other.State == "unknown") && other.Intent != "" && strings.HasPrefix(other.Intent, p.Address+"\x00") {
				return ErrConflict
			}
		}
		op = Operation{ID: id(), ProjectID: p.ProjectID, RunID: p.RunID, StepID: p.StepID, Key: p.Key, Intent: p.Address + "\x00" + hash, Address: p.Address, Change: p.Change, SourceOperationID: p.SourceOperationID, State: "running", Created: time.Now().UTC()}
		if p.Change == Rollback {
			st.Compensations[source.ID] = op.ID
		}
		if p.Change == Adopt {
			op.AdoptKey = p.ResourceKey
		}
		var err error
		lockAddress := p.Address
		if p.Change == Move || s.lockScope == "project" {
			lockAddress = ""
		}
		lease, err = acquire(st, LeaseRequest{Project: p.ProjectID, Resource: lockAddress, Owner: op.ID}, time.Now(), 30*time.Second)
		if err != nil {
			return err
		}
		st.OperationLeases[op.ID] = lease
		st.Pending[op.ID] = Pending{Project: p.ProjectID, Address: p.Address, From: p.From, ResourceKey: p.ResourceKey, Change: p.Change, Inputs: s.withoutSecrets(p.Address, p.Inputs), Before: before, PreventDestroy: p.PreventDestroy, ProtectSet: p.ProtectSet, Dependencies: p.Dependencies, SourceOperationID: p.SourceOperationID, SourceChange: p.SourceChange}
		st.Operations[op.ID] = op
		st.Keys[key] = op.ID
		st.KeyIntents[key] = op.Intent
		st.KeyExpires[key] = op.Created.Add(s.keyTTL)
		enqueue(st, s.id, op, s.subscriptions, "operation.accepted")
		fresh = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !fresh {
		return s.publicOperation(op), nil
	}
	s.observeOperation(ctx, "operation.accepted", op)
	work, cancel := context.WithCancel(context.WithoutCancel(ctx))
	s.mu.Lock()
	s.running[op.ID] = cancel
	s.workers.Add(1)
	s.mu.Unlock()
	go func() {
		defer s.workers.Done()
		defer cancel()
		defer func() { s.mu.Lock(); delete(s.running, op.ID); s.mu.Unlock() }()
		renewDone := make(chan struct{})
		defer close(renewDone)
		go func() {
			ticker := time.NewTicker(10 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-renewDone:
					return
				case <-work.Done():
					return
				case <-ticker.C:
					if _, err := RenewLeases(context.WithoutCancel(work), s.store, []LeaseToken{lease}, time.Now(), 30*time.Second); err != nil {
						cancel()
						return
					}
				}
			}
		}()
		s.finish(work, p, op, before, handler, lease)
	}()
	return op, nil
}

func (s *Server) finish(ctx context.Context, p params, op Operation, before *Binding, handler MutationHandler, token LeaseToken) {
	var result MutationResult
	var mutationErr error
	if handler != nil {
		func() {
			defer func() {
				if recover() != nil {
					mutationErr = ErrUnknown
				}
			}()
			files, err := s.fileRefs(p)
			if err != nil && (p.Change == Create || p.Change == Update || p.Change == Replace) {
				mutationErr = err
				return
			}
			result, mutationErr = handler(ctx, Mutation{ProjectID: p.ProjectID, OperationID: op.ID, Change: p.Change, Before: before, Desired: p.Inputs, Address: p.Address, Files: files})
		}()
	}
	if mutationErr == nil && handler != nil && p.Change != Delete && p.Change != Action {
		typ, _, _ := strings.Cut(p.Address, ".")
		if !validOutputs(s.types[typ].resource, result.Outputs) {
			mutationErr = ErrUnknown
		}
		if p.Change == Adopt && s.types[typ].resource.Validate(result.Fields) != nil {
			mutationErr = ErrConflict
		}
	}
	if p.Change == Replace {
		ph := result.Phases
		if mutationErr != nil && len(ph) > 0 {
			mutationErr = ErrUnknown
		}
		typ, _, _ := strings.Cut(p.Address, ".")
		first, second := Create, Delete
		if s.types[typ].handlers.ReplacementOrder == "delete_before_create" {
			first, second = Delete, Create
		}
		if mutationErr == nil && (len(ph) != 2 || ph[0].ID == "" || ph[1].ID == "" || ph[0].ID == ph[1].ID || ph[0].Change != first || ph[1].Change != second || ph[0].State != "succeeded" || ph[1].State != "succeeded") {
			mutationErr = ErrUnknown
		}
		op.Phases = ph
	}
	// Never use a cancelled HTTP context to discard a confirmed product result.
	finish := context.WithoutCancel(ctx)
	commitErr := s.store.Update(finish, func(st *State) error {
		current, ok := st.Operations[op.ID]
		if !ok || (current.State != "running" && current.State != "cancel_requested") {
			return ErrConflict
		}
		lease, ok := st.OperationLeases[op.ID]
		if !ok || lease.Key != token.Key || lease.Owner != token.Owner || lease.Generation != token.Generation {
			return ErrConflict
		}
		if !ok || !validLease(st, lease, time.Now()) {
			op.State = "unknown"
			op.Failure = "LEASE_LOST"
			st.Operations[op.ID] = op
			enqueue(st, s.id, op, s.subscriptions, "operation.unknown")
			return nil
		}
		if mutationErr == nil && !validIdentity(st, p, result) {
			mutationErr = ErrUnknown
		}
		if errors.Is(mutationErr, ErrUnknown) {
			op.State = "unknown"
			op.Failure = "OUTCOME_UNKNOWN"
		} else if errors.Is(mutationErr, context.Canceled) {
			op.State = "cancelled"
		} else if mutationErr != nil {
			op.State = "failed"
			op.Failure = publicCode(mutationErr)
		} else {
			op.State = "succeeded"
			op.RollbackRef = result.RollbackRef
			k := bindingKey(p.ProjectID, p.Address)
			if p.Change == Rollback {
				switch p.SourceChange {
				case Create:
					delete(st.Bindings, k)
				case Update, Delete:
					typ, _, _ := strings.Cut(p.Address, ".")
					fields, err := s.types[typ].resource.Normalize(result.Fields)
					if err != nil {
						op.State, op.Failure = "unknown", "OUTCOME_UNKNOWN"
						break
					}
					fields = s.withoutSecrets(p.Address, fields)
					b := Binding{ProjectID: p.ProjectID, Address: p.Address, ResourceKey: id(), Revision: "1", Fields: fields, Baseline: fields, Outputs: result.Outputs}
					if before != nil {
						b.ResourceKey = before.ResourceKey
						b.Revision = nextRevision(before.Revision)
						b.PreventDestroy = before.PreventDestroy
						b.Dependencies = before.Dependencies
					}
					applyIdentity(&b, result)
					st.Bindings[k], op.Result = b, &b
				default:
					op.State, op.Failure = "unknown", "OUTCOME_UNKNOWN"
				}
			} else if p.Change == Action {
				// Successful actions do not create or update bindings.
			} else if p.Change == Move {
				b := *before
				delete(st.Bindings, bindingKey(p.ProjectID, p.From))
				b.Address = p.Address
				b.Revision = nextRevision(b.Revision)
				st.Bindings[k] = b
				op.Result = &b
			} else if p.Change == BindingUpdate {
				b := *before
				if p.ProtectSet {
					b.PreventDestroy = p.PreventDestroy
				}
				if p.Dependencies != nil {
					b.Dependencies = p.Dependencies
				}
				b.Revision = nextRevision(b.Revision)
				st.Bindings[k] = b
				op.Result = &b
			} else if p.Change == Delete {
				delete(st.Bindings, k)
			} else {
				fields := result.Fields
				if fields == nil {
					fields = p.Inputs
				}
				fields = s.withoutSecrets(p.Address, fields)
				key := id()
				if p.Change == Adopt {
					key = p.ResourceKey
				}
				b := Binding{ProjectID: p.ProjectID, Address: p.Address, ResourceKey: key, Revision: "1", Fields: fields, Outputs: result.Outputs, Baseline: fields, PreventDestroy: p.PreventDestroy, Dependencies: p.Dependencies}
				if before != nil && p.Change != Replace {
					b.ResourceKey = before.ResourceKey
					b.Revision = nextRevision(before.Revision)
				}
				applyIdentity(&b, result)
				st.Bindings[k] = b
				op.Result = &b
			}
		}
		if terminal(op.State) {
			op.Finished = time.Now().UTC()
		}
		if p.Change == Rollback && (op.State == "failed" || op.State == "cancelled") {
			delete(st.Compensations, p.SourceOperationID)
		}
		if p.Change == Rollback && op.State == "succeeded" {
			st.Compensations[p.SourceOperationID] = "succeeded:" + op.ID
		}
		st.Operations[op.ID] = op
		l := st.Leases[lease.Key]
		l.Expires = time.Time{}
		st.Leases[lease.Key] = l
		delete(st.OperationLeases, op.ID)
		if terminal(op.State) {
			delete(st.Pending, op.ID)
		}
		kind := "operation.failed"
		if op.State == "cancelled" {
			kind = "operation.cancelled"
		}
		if op.State == "unknown" {
			kind = "operation.unknown"
		}
		if op.State == "succeeded" {
			kind = "resource." + map[Change]string{Create: "created", Update: "updated", Delete: "deleted", Replace: "replaced", BindingUpdate: "binding_updated", Move: "moved", Adopt: "adopted"}[p.Change]
			if p.Change == Action {
				kind = "action.completed"
			}
			if p.Change == Rollback {
				kind = "rollback.completed"
			}
		}
		enqueue(st, s.id, op, s.subscriptions, kind)
		return nil
	})
	if commitErr == nil {
		s.observeOperation(ctx, "operation.completed", op)
	}
}

func (s *Server) cancel(ctx context.Context, p params) (any, error) {
	if p.OperationID == "" {
		return nil, ErrConflict
	}
	var op Operation
	err := s.store.Update(ctx, func(st *State) error {
		var ok bool
		op, ok = st.Operations[p.OperationID]
		if !ok || op.ProjectID != p.ProjectID {
			return ErrConflict
		}
		if op.State == "running" {
			s.mu.Lock()
			cancel := s.running[op.ID]
			s.mu.Unlock()
			if cancel == nil {
				return ErrUnknown
			}
			op.State = "cancel_requested"
			st.Operations[op.ID] = op
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if op.State == "cancel_requested" {
		s.mu.Lock()
		cancel := s.running[op.ID]
		s.mu.Unlock()
		if cancel != nil {
			cancel()
		}
	}
	return s.publicOperation(op), nil
}
