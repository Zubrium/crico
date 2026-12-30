// Package cli provides the Crico engine without terminal dependencies.
package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"github.com/Zubrium/crico/cli/internal/config"
	"go.yaml.in/yaml/v3"
)

type Field struct {
	Description     string           `json:"description,omitempty"`
	Type            string           `json:"type"`
	Required        bool             `json:"required"`
	Sensitive       bool             `json:"sensitive,omitempty"`
	RequiresReplace bool             `json:"requires_replace,omitempty"`
	Nullable        bool             `json:"nullable,omitempty"`
	HasDefault      bool             `json:"has_default,omitempty"`
	Default         any              `json:"default,omitempty"`
	Element         *Field           `json:"element,omitempty"`
	Fields          map[string]Field `json:"fields,omitempty"`
}
type Resource struct {
	Type             string           `json:"type"`
	Description      string           `json:"description,omitempty"`
	Examples         []string         `json:"examples,omitempty"`
	Fields           map[string]Field `json:"fields"`
	Outputs          map[string]Field `json:"outputs,omitempty"`
	Preflight        bool             `json:"preflight,omitempty"`
	Operations       []string         `json:"operations,omitempty"`
	Rollback         []string         `json:"rollback,omitempty"`
	ReplacementOrder string           `json:"replacement_order,omitempty"`
	Blocks           map[string]Block `json:"blocks,omitempty"`
}
type Block struct {
	Fields   map[string]Field `json:"fields"`
	Blocks   map[string]Block `json:"blocks,omitempty"`
	Single   bool             `json:"single,omitempty"`
	MinItems int              `json:"min_items,omitempty"`
	MaxItems int              `json:"max_items,omitempty"`
}
type Schema struct {
	EventTypes      []EventType         `json:"event_types,omitempty"`
	BatchGroupSize  int                 `json:"batch_group_size,omitempty"`
	BatchTypes      []string            `json:"batch_types,omitempty"`
	AtomicGroupSize int                 `json:"atomic_group_size,omitempty"`
	AtomicTypes     []string            `json:"atomic_types,omitempty"`
	API             string              `json:"api_version"`
	ID              string              `json:"service_id"`
	Version         string              `json:"schema_version"`
	Resources       map[string]Resource `json:"resources"`
	Actions         map[string]Resource `json:"actions,omitempty"`
	Functions       map[string]Function `json:"functions,omitempty"`
	DataSources     map[string]Resource `json:"data_sources,omitempty"`
	Capabilities    map[string]bool     `json:"capabilities,omitempty"`
	MaxParallelism  int                 `json:"max_parallelism"`
}
type EventType struct {
	Type    string           `json:"type"`
	Version string           `json:"version"`
	Fields  map[string]Field `json:"fields"`
}
type Step struct {
	Files             map[string]FileReference `json:"files,omitempty"`
	Secrets           map[string]SecretBinding `json:"secrets,omitempty"`
	Service           string                   `json:"service"`
	Address           string                   `json:"address"`
	Change            string                   `json:"change"`
	Desired           map[string]any           `json:"desired,omitempty"`
	ResourceKey       string                   `json:"resource_key,omitempty"`
	Revision          *string                  `json:"expected_revision,omitempty"`
	PreventDestroy    bool                     `json:"prevent_destroy,omitempty"`
	ProtectSet        bool                     `json:"protect_set,omitempty"`
	From              string                   `json:"from,omitempty"`
	Dependencies      []string                 `json:"dependencies,omitempty"`
	ReplacementOrder  string                   `json:"replacement_order,omitempty"`
	ReadDigest        string                   `json:"read_digest,omitempty"`
	SourceOperationID string                   `json:"source_operation_id,omitempty"`
	RollbackRef       string                   `json:"rollback_ref,omitempty"`
	SourceChange      string                   `json:"source_change,omitempty"`
	Reason            string                   `json:"reason,omitempty"`
	IgnoreChanges     []string                 `json:"ignore_changes,omitempty"`
	WaitFor           []string                 `json:"wait_for,omitempty"`
}
type Report struct {
	PriorDeletions int               `json:"prior_deletions,omitempty"`
	Groups         []ChangeGroup     `json:"groups,omitempty"`
	Migration      *MigrationPlan    `json:"migration,omitempty"`
	Doctor         *DoctorReport     `json:"doctor,omitempty"`
	Format         *FormatResult     `json:"format,omitempty"`
	HCL            string            `json:"hcl,omitempty"`
	Drift          *DriftReport      `json:"drift,omitempty"`
	DeadLetters    []DeadLetter      `json:"dead_letters,omitempty"`
	Operation      *Operation        `json:"operation,omitempty"`
	Delivery       *DeadLetter       `json:"delivery,omitempty"`
	Project        string            `json:"project_id"`
	Mode           string            `json:"mode,omitempty"`
	Run            *RunResult        `json:"run,omitempty"`
	Schemas        map[string]Schema `json:"schemas,omitempty"`
	Steps          []Step            `json:"steps,omitempty"`
	FullDeletion   []string          `json:"full_deletion,omitempty"`
	Policies       []Decision        `json:"policies,omitempty"`
	Deferred       []string          `json:"deferred,omitempty"`
	Targets        []string          `json:"targets,omitempty"`
	SourceRun      string            `json:"source_run_id,omitempty"`
	Preflight      *PreflightReport  `json:"preflight,omitempty"`
}
type Engine struct {
	FileDirs            []string
	Connections         map[string]Connection
	Dir                 string
	Policies            []Policy
	MaxParallelism      int
	SecretProviders     map[string]SecretProvider
	SecretDirs          []string
	CredentialProviders map[string]CredentialProvider
}

func (e Engine) discover(ctx context.Context) (config.Config, Report, error) {
	c, err := e.load()
	report := Report{Project: c.Project, Schemas: map[string]Schema{}}
	if err != nil {
		return c, report, err
	}
	for name, service := range c.Services {
		var schema Schema
		err = e.call(ctx, c, name, "discovery", map[string]any{"api_versions": []string{"1"}}, &schema)
		if err != nil {
			return c, report, fmt.Errorf("%s: %w", name, err)
		}
		if schema.API != "1" || schema.ID == "" || schema.Version != service.Version || schema.Resources == nil || schema.MaxParallelism <= 0 {
			return c, report, errors.New("incompatible service: " + name)
		}
		if schema.AtomicGroupSize < 0 || schema.AtomicGroupSize == 1 || schema.AtomicGroupSize > 100 ||
			(schema.AtomicGroupSize > 0) != (len(schema.AtomicTypes) > 0) {
			return c, report, fmt.Errorf("invalid atomic group capability: %s", name)
		}
		for _, typ := range schema.AtomicTypes {
			if _, ok := schema.Resources[typ]; !ok {
				return c, report, fmt.Errorf("unknown atomic type: %s", typ)
			}
		}
		if schema.BatchGroupSize < 0 || schema.BatchGroupSize == 1 || schema.BatchGroupSize > 100 ||
			(schema.BatchGroupSize > 0) != (len(schema.BatchTypes) > 0) {
			return c, report, fmt.Errorf("invalid batch group capability: %s", name)
		}
		for _, typ := range schema.BatchTypes {
			if _, ok := schema.Resources[typ]; !ok {
				return c, report, fmt.Errorf("unknown batch type: %s", typ)
			}
		}
		report.Schemas[name] = schema
	}
	return c, report, nil
}
func (e Engine) Schema(ctx context.Context) (Report, error) {
	_, r, err := e.discover(ctx)
	return r, err
}
func (e Engine) Manifest(ctx context.Context, update bool) (Report, error) {
	_, r, err := e.discover(ctx)
	if err != nil {
		return r, err
	}
	return r, e.verifyManifest(r, update)
}
func (e Engine) verifyManifest(r Report, update bool) error {
	m := config.Manifest{Version: "1", Project: r.Project}
	for k, s := range r.Schemas {
		m.Services = append(m.Services, config.Entry{Name: k, ID: s.ID})
	}
	sort.Slice(m.Services, func(i, j int) bool { return m.Services[i].Name < m.Services[j].Name })
	path := filepath.Join(e.Dir, "crico.manifest.yaml")
	var old config.Manifest
	err := config.ReadYAML(path, &old)
	if err == nil {
		if old.Version != "1" || old.Project != r.Project {
			return errors.New("manifest mismatch")
		}
		seen := map[string]bool{}
		for _, entry := range old.Services {
			if seen[entry.Name] || entry.ID == "" || !slices.Contains(m.Services, entry) {
				return errors.New("service identity mismatch")
			}
			seen[entry.Name] = true
		}
		if len(old.Services) == len(m.Services) {
			return nil
		}
		if !update {
			return errors.New("incomplete manifest")
		}
	} else if !update || !errors.Is(err, os.ErrNotExist) {
		return err
	}
	data, err := yaml.Marshal(m)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(e.Dir, ".manifest-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return errors.New("manifest write failed")
	}
	return os.Rename(f.Name(), path)
}
func (e Engine) Validate(ctx context.Context) (Report, error) { return e.evaluate(ctx, false) }
func (e Engine) Plan(ctx context.Context) (Report, error)     { return e.evaluate(ctx, true) }
func (e Engine) PlanTarget(ctx context.Context, targets []string) (Report, error) {
	if len(targets) == 0 {
		return Report{}, errors.New("target required")
	}
	return e.evaluate(ctx, true, targets...)
}
func (e Engine) evaluate(ctx context.Context, plan bool, targets ...string) (Report, error) {
	c, r, err := e.discover(ctx)
	if err != nil {
		return r, err
	}
	if err = e.bindFunctions(ctx, &c, r); err != nil {
		return r, err
	}
	selected := map[string]bool{}
	if len(targets) > 0 {
		r.Mode = "target"
		r.Targets = append([]string(nil), targets...)
		sort.Strings(r.Targets)
		byAddr := map[string]config.Resource{}
		for _, res := range c.Resources {
			byAddr[res.Address()] = res
		}
		var visit func(string) error
		visit = func(addr string) error {
			if selected[addr] {
				return nil
			}
			res, ok := byAddr[addr]
			if !ok {
				return fmt.Errorf("unknown target %s", addr)
			}
			selected[addr] = true
			for _, dep := range res.Dependencies {
				if err := visit(dep); err != nil {
					return err
				}
			}
			return nil
		}
		for _, t := range targets {
			if err := visit(t); err != nil {
				return r, err
			}
		}
	}
	if plan {
		// A project may be previewed before its first manifest. Never ignore a conflicting identity.
		if err := e.verifyManifest(r, false); err != nil && !errors.Is(err, os.ErrNotExist) {
			return r, err
		}
	}
	bindings := map[string]map[string]binding{}
	if plan {
		for name, s := range r.Schemas {
			if !s.Capabilities["apply"] {
				continue
			}
			items, err := e.inventory(ctx, c, name, s, r.Project)
			if err != nil {
				return r, err
			}
			bindings[name] = map[string]binding{}
			for _, b := range items {
				if b.Project != r.Project || b.Address == "" || b.Key == "" || b.Revision == "" {
					return r, errors.New("invalid resource inventory")
				}
				if _, exists := bindings[name][b.Address]; exists {
					return r, errors.New("duplicate resource binding")
				}
				bindings[name][b.Address] = b
			}
		}
	}
	seen := map[string]map[string]bool{}
	byBinding, err := inventoryIndex(r, bindings)
	if err != nil {
		return r, err
	}
	sourceIndex := map[string]indexedBinding{}
	for _, item := range c.Resources {
		if item.Action {
			continue
		}
		b := bindings[item.Service][item.Address()]
		sourceIndex[item.Address()] = indexedBinding{Service: item.Service, ServiceID: r.Schemas[item.Service].ID, Binding: b}
	}
	confirmedOutputs := map[string]bool{}
	dataArguments := map[string]map[string]any{}
	moving := map[string]bool{}
	if plan {
		byAddress := map[string]config.Resource{}
		for _, res := range c.Resources {
			if !res.Action {
				byAddress[res.Address()] = res
			}
		}
		for _, m := range c.Moves {
			if len(targets) > 0 && !selected[m.To] {
				continue
			}
			res := byAddress[m.To]
			name := res.Service
			items, ok := bindings[name]
			if !ok {
				return r, fmt.Errorf("service cannot move: %s", name)
			}
			src, old := items[m.From]
			_, dst := items[m.To]
			if old && dst {
				return r, fmt.Errorf("ambiguous move: %s to %s", m.From, m.To)
			}
			if !old {
				continue
			}
			if seen[name] == nil {
				seen[name] = map[string]bool{}
			}
			seen[name][m.From] = true
			seen[name][m.To] = true
			moving[m.To] = true
			p := common(r.Schemas[name], r.Project)
			p["address"] = m.To
			p["desired"] = map[string]any{"kind": "move", "from": m.From}
			var result planned
			if err := e.call(ctx, c, name, "changes.plan", p, &result); err != nil {
				return r, err
			}
			if result.Change != "move" || result.Key != src.Key || result.Revision == nil || *result.Revision != src.Revision {
				return r, errors.New("invalid move plan")
			}
			r.Steps = append(r.Steps, Step{Service: name, Address: m.To, From: m.From, Change: "move", ResourceKey: src.Key, Revision: result.Revision, PreventDestroy: result.Protected})
			r.Deferred = append(r.Deferred, m.To)
		}
	}
	ordered, err := config.OrderedResources(c.Resources)
	if err != nil {
		return r, err
	}
	outputs, err := initialOutputs(c, r)
	if err != nil {
		return r, err
	}
	deferred := map[string]bool{}
	dataDeps := map[string][]string{}
	for _, item := range ordered {
		s := r.Schemas[item.Service]
		def, ok := s.Resources[item.Type]
		if item.Action {
			def, ok = s.Actions[item.Type]
		}
		if item.Data {
			def, ok = s.DataSources[item.Type]
		}
		addr := item.Address()
		// Preserve resource dependencies through read-only data sources in the
		// product's stored binding graph, including for later deletion.
		deps := map[string]bool{}
		for _, dep := range item.Dependencies {
			deps[dep] = true
			for _, ancestor := range dataDeps[dep] {
				deps[ancestor] = true
			}
		}
		item.Dependencies = nil
		for dep := range deps {
			item.Dependencies = append(item.Dependencies, dep)
		}
		sort.Strings(item.Dependencies)
		if item.Data {
			dataDeps[addr] = item.Dependencies
		}
		if len(targets) > 0 && !selected[addr] {
			continue
		}
		if !ok || def.Type != item.Type {
			return r, errors.New("unknown type: " + addr)
		}
		fields := map[string]any{}
		sources := map[string]SecretRef{}
		files := map[string]FileReference{}
		values, err := c.EvalResource(item, outputs, blockSpecs(def.Blocks))
		if err != nil {
			return r, err
		}
		unknown := false
		for k, v := range values {
			f, exists := def.Fields[k]
			if !exists {
				return r, fmt.Errorf("unknown field: %s.%s", addr, k)
			}
			if f.Type == "file" {
				if !s.Capabilities["files"] {
					return r, fmt.Errorf("service does not support file uploads: %s", item.Service)
				}
				ref, ok := config.FileReference(v)
				if !ok || item.Action || item.Data {
					return r, fmt.Errorf("file input requires file(): %s.%s", addr, k)
				}
				file, err := e.describeFile(ref.Path)
				if err != nil {
					return r, err
				}
				files[k] = file
				fields[k] = file.descriptor()
				continue
			}
			if sensitive(f) {
				ref, ok := config.SecretSource(v)
				if f.Type != "string" || item.Action || item.Data {
					return r, fmt.Errorf("sensitive input requires a direct secret reference: %s.%s", addr, k)
				}
				if ok {
					sources[k] = SecretRef{Provider: ref.Provider, ID: ref.ID}
				} else {
					source, found := serviceSecret(item.Expressions[k], sourceIndex, r.Schemas)
					if !found {
						return r, fmt.Errorf("sensitive input requires a direct secret reference: %s.%s", addr, k)
					}
					if !confirmedOutputs[source.Address] {
						unknown = true
						continue
					}
					if source.Kind == "data" {
						source.Arguments = dataArguments[source.Address]
					}
					sources[k] = source
				}
				continue
			}
			if v.ContainsMarked() {
				return r, fmt.Errorf("sensitive value cannot be used as a public input: %s.%s", addr, k)
			}
			value, known, err := decodeField(f, v)
			if err != nil {
				return r, fmt.Errorf("invalid field: %s.%s", addr, k)
			}
			if !known {
				unknown = true
				continue
			}
			fields[k] = value
		}
		for k, f := range def.Fields {
			if _, present := values[k]; f.Required && !f.HasDefault && !present {
				return r, fmt.Errorf("required: %s.%s", addr, k)
			}
			if _, present := values[k]; !present && f.HasDefault {
				fields[k] = f.Default
			}
		}
		for _, path := range item.Lifecycle.IgnoreChanges {
			if f, ok := def.Fields[path]; !ok || sensitive(f) {
				return r, fmt.Errorf("unknown ignore_changes path: %s.%s", addr, path)
			}
		}
		if moving[addr] {
			deferred[addr] = true
			continue
		}
		if !plan {
			continue
		}
		// Defer secret resolution until its source operation is confirmed.
		for _, dep := range item.Dependencies {
			if deferred[dep] {
				unknown = true
			}
		}
		if unknown {
			deferred[addr] = true
			r.Deferred = append(r.Deferred, addr)
			r.Steps = append(r.Steps, Step{Service: item.Service, Address: addr, Change: "deferred", Dependencies: item.Dependencies})
			if !item.Action && !item.Data {
				if seen[item.Service] == nil {
					seen[item.Service] = map[string]bool{}
				}
				seen[item.Service][addr] = true
			}
			continue
		}
		secretValues, secretBindings, err := e.bindSecrets(ctx, c, item.Service, s, r.Schemas, r.Project, addr, sources, nil)
		if err != nil {
			return r, err
		}
		publicFields := make(map[string]any, len(fields))
		for k, v := range fields {
			publicFields[k] = v
		}
		for k, v := range secretValues {
			fields[k] = v
		}
		if !item.Action && !item.Data && seen[item.Service] == nil {
			seen[item.Service] = map[string]bool{}
		}
		if !item.Action && !item.Data {
			seen[item.Service][addr] = true
		}
		for _, dep := range item.Dependencies {
			if deferred[dep] {
				unknown = true
			}
		}
		if unknown {
			deferred[addr] = true
			r.Deferred = append(r.Deferred, addr)
			r.Steps = append(r.Steps, Step{Service: item.Service, Address: addr, Change: "deferred", Dependencies: item.Dependencies})
			continue
		}
		if item.Data {
			step, err := e.readData(ctx, c, s, r.Project, item, def, fields, outputs[addr])
			if err != nil {
				return r, err
			}
			step.Dependencies = append([]string(nil), item.Dependencies...)
			r.Steps = append(r.Steps, step)
			confirmedOutputs[addr], dataArguments[addr] = true, fields
			continue
		}
		params := common(s, r.Project)
		params["address"] = addr
		kind := "resource"
		if item.Action {
			kind = "action"
		}
		params["desired"] = map[string]any{"kind": kind, "fields": fields}
		if !item.Action && !item.Data && len(item.Lifecycle.IgnoreChanges) > 0 {
			params["ignore_changes"] = item.Lifecycle.IgnoreChanges
		}
		refs, ready := planRefs(item.Dependencies, byBinding)
		if ready {
			params["dependencies"] = refs
		}
		if item.Lifecycle.PreventDestroy != nil {
			params["protect_set"] = true
			params["prevent_destroy"] = *item.Lifecycle.PreventDestroy
		}
		var result planned
		if err := e.call(ctx, c, item.Service, "changes.plan", params, &result); err != nil {
			return r, err
		}
		if result.Change != "create" && result.Change != "noop" && result.Change != "update" && result.Change != "binding_update" && result.Change != "replace" && !(item.Action && result.Change == "action") {
			return r, errors.New("unsupported change")
		}
		if len(files) == 0 {
			files = nil
		}
		step := Step{Service: item.Service, Address: addr, Change: result.Change, Secrets: secretBindings, Files: files}
		if len(item.Lifecycle.IgnoreChanges) > 0 && result.EffectiveFields != nil {
			publicFields = result.EffectiveFields
			step.IgnoreChanges = item.Lifecycle.IgnoreChanges
		}
		if result.Change == "replace" {
			if result.Order != "create_before_delete" && result.Order != "delete_before_create" {
				return r, errors.New("invalid replacement order")
			}
			step.ReplacementOrder = result.Order
			if item.Lifecycle.CreateBeforeDestroy && result.Order != "create_before_delete" {
				return r, fmt.Errorf("create_before_destroy unsupported for %s", addr)
			}
		}
		step.Dependencies = append([]string(nil), item.Dependencies...)
		sort.Strings(step.Dependencies)
		if result.Change == "noop" && !ready {
			step.Change = "binding_update"
		}
		if s.Capabilities["apply"] {
			step.Desired, step.ResourceKey, step.Revision = publicFields, result.Key, result.Revision
			step.PreventDestroy, step.ProtectSet = result.Protected, item.Lifecycle.PreventDestroy != nil
		}
		r.Steps = append(r.Steps, step)
		if !item.Action && result.Change == "noop" && s.Capabilities["apply"] {
			if b, ok := bindings[item.Service][addr]; ok {
				confirmedOutputs[addr] = true
				if err := e.readOutputs(ctx, c, s, r.Project, item, b, outputs[addr]); err != nil {
					return r, err
				}
			}
		}
	}
	if plan {
		for name, items := range bindings {
			if len(targets) > 0 {
				continue
			}
			s := r.Schemas[name]
			if len(items) > 0 && len(seen[name]) == 0 {
				r.FullDeletion = append(r.FullDeletion, name)
			}
			for addr, b := range items {
				if seen[name][addr] {
					continue
				}
				if b.Protected {
					return r, fmt.Errorf("resource protected: %s", addr)
				}
				params := common(s, r.Project)
				params["address"] = addr
				params["desired"] = map[string]any{"kind": "delete"}
				var result planned
				if err := e.call(ctx, c, name, "changes.plan", params, &result); err != nil {
					return r, err
				}
				if result.Change != "delete" || result.Key != b.Key || result.Revision == nil || *result.Revision != b.Revision {
					return r, errors.New("invalid delete plan")
				}
				r.Steps = append(r.Steps, Step{Service: name, Address: addr, Change: "delete", ResourceKey: b.Key, Revision: result.Revision})
			}
		}
		sort.Strings(r.FullDeletion)
		sort.Strings(r.Deferred)
		if err := orderSteps(&r, byBinding); err != nil {
			return r, err
		}
		planGroups(&r)
		if err := e.evaluatePolicies(ctx, c, &r); err != nil {
			return r, err
		}
	}
	return r, nil
}
