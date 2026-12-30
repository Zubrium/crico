package sdk

import (
	"context"
	"crypto/rand"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Zubrium/crico/sdk/domain"
	"github.com/Zubrium/crico/sdk/domain/schema"
)

type Config struct {
	Observer                 Observer
	ServiceID, SchemaVersion string
	Registry                 *Registry
	Access                   AccessProvider
	Store                    Store
	StatusTTL, KeyTTL        time.Duration
	Subscriptions            []Subscription
	RPCMiddleware            []RPCMiddleware
	Reconciler               Reconciler
	MaxParallelism           int
	// CursorKey may be shared by replicas to continue consistent list traversals.
	CursorKey []byte
	PageSize  int
	// SecretKey must be stable across replicas and restarts for sensitive inputs.
	SecretKey []byte
	// LockScope is "resource" (default) or "project".
	LockScope   string
	Files       FileStore
	UploadKey   []byte
	MaxFileSize int64
	AtomicGroup *AtomicGroup
	BatchGroup  *BatchGroup
}
type Server struct {
	observer          Observer
	registryMu        sync.RWMutex
	events            map[string]schema.Event
	id, version       string
	access            AccessProvider
	types             map[string]registration
	actions           map[string]actionRegistration
	functions         map[string]functionRegistration
	data              map[string]dataRegistration
	store             Store
	statusTTL, keyTTL time.Duration
	subscriptions     []Subscription
	mu                sync.Mutex
	running           map[string]context.CancelFunc
	workers           sync.WaitGroup
	rpcMiddleware     []RPCMiddleware
	reconciler        Reconciler
	maxParallelism    int
	migrations        []schema.Migration
	cursorKey         []byte
	pageSize          int
	secretKey         []byte
	lockScope         string
	files             FileStore
	uploadKey         []byte
	maxFileSize       int64
	atomicGroup       *AtomicGroup
	batchGroup        *BatchGroup
}
type RPCInfo struct{ Method, ServiceID, ProjectID, Address, RunID, StepID string }
type RPCNext func(context.Context) (any, error)
type RPCMiddleware func(context.Context, RPCInfo, RPCNext) (any, error)

func NewServer(c Config) (*Server, error) {
	if c.ServiceID == "" || c.SchemaVersion == "" || c.Access == nil || c.Store == nil || c.Registry == nil || len(c.Registry.types)+len(c.Registry.actions)+len(c.Registry.functions)+len(c.Registry.data) == 0 {
		return nil, errors.New("incomplete server configuration")
	}
	if c.Store != nil && (c.StatusTTL <= 0 || c.KeyTTL <= 0) {
		return nil, errors.New("both retention intervals required")
	}
	if c.MaxParallelism < 0 {
		return nil, errors.New("invalid parallelism")
	}
	if c.MaxParallelism == 0 {
		c.MaxParallelism = 1
	}
	if c.LockScope == "" {
		c.LockScope = "resource"
	}
	if c.LockScope != "resource" && c.LockScope != "project" {
		return nil, errors.New("invalid lock scope")
	}
	if c.LockScope == "project" {
		c.MaxParallelism = 1
	}
	if c.Files != nil && len(c.UploadKey) < 32 {
		return nil, errors.New("file store requires a stable upload key")
	}
	if c.MaxFileSize == 0 {
		c.MaxFileSize = 64 << 20
	}
	if c.MaxFileSize < 0 || c.MaxFileSize > 1<<40 {
		return nil, errors.New("invalid file size limit")
	}
	if c.AtomicGroup != nil {
		if c.AtomicGroup.MaxSize < 2 || c.AtomicGroup.MaxSize > 100 || c.AtomicGroup.Apply == nil || len(c.AtomicGroup.Types) == 0 {
			return nil, errors.New("invalid atomic group configuration")
		}
		for _, typ := range c.AtomicGroup.Types {
			if _, ok := c.Registry.types[typ]; !ok {
				return nil, errors.New("unknown atomic resource type")
			}
		}
	}
	if c.BatchGroup != nil {
		if c.BatchGroup.MaxSize < 2 || c.BatchGroup.MaxSize > 100 || c.BatchGroup.Apply == nil || len(c.BatchGroup.Types) == 0 {
			return nil, errors.New("invalid batch group configuration")
		}
		for _, typ := range c.BatchGroup.Types {
			if _, ok := c.Registry.types[typ]; !ok {
				return nil, errors.New("unknown batch resource type")
			}
		}
	}
	if c.PageSize == 0 {
		c.PageSize = 200
	}
	if c.PageSize < 1 || c.PageSize > 1000 || len(c.CursorKey) > 0 && len(c.CursorKey) < 32 {
		return nil, errors.New("invalid pagination configuration")
	}
	if len(c.SecretKey) > 0 && len(c.SecretKey) < 32 {
		return nil, errors.New("invalid secret binding key")
	}
	for _, entry := range c.Registry.types {
		for _, f := range entry.resource.Fields {
			if f.Type == "file" && c.Files == nil {
				return nil, errors.New("file inputs require a file store")
			}
			if f.ContainsSensitive() && (len(c.SecretKey) < 32 || entry.handlers.Read == nil) {
				return nil, errors.New("sensitive inputs require a binding key and a product read handler")
			}
		}
	}
	if len(c.CursorKey) == 0 {
		c.CursorKey = make([]byte, 32)
		if _, err := rand.Read(c.CursorKey); err != nil {
			return nil, err
		}
	}
	seen := map[string]bool{}
	for _, sub := range c.Subscriptions {
		if c.Store == nil || sub.ID == "" || seen[sub.ID] || sub.Handler == nil || sub.MaxAttempts < 0 ||
			sub.MaxAttempts == 0 && sub.MaxDelay <= 0 || sub.Delay <= 0 {
			return nil, errors.New("invalid subscription")
		}
		seen[sub.ID] = true
	}
	s := &Server{store: c.Store, statusTTL: c.StatusTTL, keyTTL: c.KeyTTL, subscriptions: append([]Subscription(nil), c.Subscriptions...), id: c.ServiceID, version: c.SchemaVersion, access: c.Access, types: maps.Clone(c.Registry.types), running: map[string]context.CancelFunc{}, rpcMiddleware: append([]RPCMiddleware(nil), c.RPCMiddleware...)}
	s.reconciler = c.Reconciler
	s.observer = c.Observer
	s.cursorKey = append([]byte(nil), c.CursorKey...)
	s.secretKey = append([]byte(nil), c.SecretKey...)
	s.lockScope = c.LockScope
	s.files, s.uploadKey, s.maxFileSize = c.Files, append([]byte(nil), c.UploadKey...), c.MaxFileSize
	if c.AtomicGroup != nil {
		copy := *c.AtomicGroup
		copy.Types = append([]string(nil), copy.Types...)
		s.atomicGroup = &copy
	}
	if c.BatchGroup != nil {
		copy := *c.BatchGroup
		copy.Types = append([]string(nil), copy.Types...)
		s.batchGroup = &copy
	}
	s.pageSize = c.PageSize
	s.maxParallelism = c.MaxParallelism
	s.migrations = append([]schema.Migration(nil), c.Registry.migrations...)
	s.actions = maps.Clone(c.Registry.actions)
	s.functions = maps.Clone(c.Registry.functions)
	s.data = maps.Clone(c.Registry.data)
	s.events = maps.Clone(c.Registry.events)
	for _, m := range c.RPCMiddleware {
		if m == nil {
			return nil, errors.New("nil RPC middleware")
		}
	}
	return s, nil
}

type params = domain.Params

type rpcFault struct {
	number int
	code   string
}

func (f rpcFault) Error() string { return f.code }
func (s *Server) dispatch(ctx context.Context, method string, p params) (any, error) {
	switch method {
	case "discovery":
		if !slices.Contains(p.Versions, "1") {
			return nil, rpcFault{-32002, "INCOMPATIBLE_RPC"}
		}
		validation := false
		types := map[string]schema.Resource{}
		for name, t := range s.types {
			types[name] = t.resource
			validation = validation || len(t.handlers.Validators) > 0
		}
		actions := map[string]schema.Action{}
		for name, a := range s.actions {
			actions[name] = a.schema
		}
		functions := map[string]schema.Function{}
		for name, f := range s.functions {
			functions[name] = f.schema
		}
		data := map[string]schema.DataSource{}
		for name, d := range s.data {
			data[name] = d.schema
		}
		result := map[string]any{"api_version": "1", "service_id": s.id, "schema_version": s.version, "resources": types, "actions": actions, "functions": functions, "data_sources": data, "max_parallelism": s.maxParallelism, "capabilities": map[string]bool{"plan": true, "apply": s.store != nil, "files": s.files != nil, "cancel": true, "events.dead_letters": true, "events.redrive": true, "validation": validation}}
		events := make([]schema.Event, 0, len(s.events))
		for _, key := range slices.Sorted(maps.Keys(s.events)) {
			events = append(events, s.events[key])
		}
		result["event_types"] = events
		if s.atomicGroup != nil {
			result["atomic_group_size"] = s.atomicGroup.MaxSize
			result["atomic_types"] = s.atomicGroup.Types
		}
		if s.batchGroup != nil {
			result["batch_group_size"] = s.batchGroup.MaxSize
			result["batch_types"] = s.batchGroup.Types
		}
		return result, nil
	case "resources.validate", "resources.list", "resources.read", "resources.drift", "resources.adopt", "resources.export", "changes.plan", "changes.apply", "changes.apply_group", "changes.apply_batch", "changes.preflight", "operations.status", "operations.list", "operations.cancel", "outputs.read", "events.dead_letters", "events.redrive", "functions.call", "data.read", "rollback.plan", "migrations.list", "secrets.bind", "changes.prepare":
		if p.API != "1" || p.ID != s.id || p.Schema != s.version || p.ProjectID == "" {
			return nil, rpcFault{-32003, "SCHEMA_CHANGED"}
		}
		if method == "resources.validate" {
			return s.validateInputs(p)
		}
		return s.projectCall(ctx, method, p)
	default:
		return nil, rpcFault{-32601, "METHOD_NOT_FOUND"}
	}
}

// Close waits for accepted operations to finish. Cancelling the wait does not cancel operations.
func (s *Server) Close(ctx context.Context) error {
	done := make(chan struct{})
	go func() { s.workers.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// HandleRPC authorizes and executes one decoded request.
func (s *Server) HandleRPC(ctx context.Context, method string, p domain.Params, evidence AccessRequest) (any, *domain.RPCFailure) {
	s.registryMu.RLock()
	defer s.registryMu.RUnlock()
	started := time.Now()
	observation := Observation{Kind: "rpc", Method: method, ProjectID: p.ProjectID, RunID: p.RunID, StepID: p.StepID, OperationID: p.OperationID, Address: p.Address}
	defer func() { observation.Duration = time.Since(started); s.observe(ctx, observation) }()
	fail := func(number int, code string) *domain.RPCFailure {
		observation.Code, observation.State = code, "failed"
		return &domain.RPCFailure{Number: number, Details: describeError(code, method, p.ProjectID, p.Address)}
	}
	authorized, code := s.authorize(ctx, evidence, method, p)
	if code != "" {
		return nil, fail(-32001, code)
	}
	next := RPCNext(func(ctx context.Context) (any, error) { return s.dispatch(ctx, method, p) })
	info := RPCInfo{Method: method, ServiceID: s.id, ProjectID: p.ProjectID, Address: p.Address, RunID: p.RunID, StepID: p.StepID}
	for i := len(s.rpcMiddleware) - 1; i >= 0; i-- {
		m, tail := s.rpcMiddleware[i], next
		next = func(ctx context.Context) (any, error) { return m(ctx, info, tail) }
	}
	result, err := next(authorized)
	if err != nil {
		var fault rpcFault
		var validation *ValidationError
		if errors.As(err, &validation) {
			failure := fail(-32602, "INVALID_PARAMS")
			failure.Details.Context["paths"] = strings.Join(validation.Paths, ",")
			failure.Details.Context["address"] = validation.Address
			return nil, failure
		}
		if errors.As(err, &fault) {
			return nil, fail(fault.number, fault.code)
		}
		return nil, fail(-32004, publicCode(err))
	}
	observation.State = "succeeded"
	return result, nil
}
func (s *Server) Observe(ctx context.Context, o Observation) { s.observe(ctx, o) }
