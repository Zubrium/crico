// Command demo-service exposes a persistent bucket example on a private Unix socket.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Zubrium/crico/sdk/application"
	"github.com/Zubrium/crico/sdk/domain/schema"
	"github.com/Zubrium/crico/sdk/presentation"
)

type access struct{}

func (access) Check(_ context.Context, r sdk.AccessRequest) (sdk.AccessDecision, error) {
	switch r.Method {
	case "discovery", "resources.validate", "changes.plan", "changes.preflight", "resources.list", "resources.read", "resources.drift", "resources.export", "changes.apply", "operations.status", "operations.list", "operations.cancel", "outputs.read", "functions.call", "data.read", "rollback.plan", "events.dead_letters", "events.redrive":
		return sdk.AccessDecision{Allowed: true}, nil
	}
	return sdk.AccessDecision{}, nil
}
func main() {
	serviceID := flag.String("service-id", "storage-01", "Stable service identity")
	data := flag.String("data", "crico-demo-state.json", "Persistent state file")
	path := flag.String("socket", "crico.sock", "Unix socket in a private directory")
	flag.Parse()
	store := &fileStore{path: *data}
	var reg sdk.Registry
	err := reg.RegisterResource(schema.Resource{
		Type: "bucket", Description: "Хранилище объектов демонстрационного сервиса.",
		Examples: []string{`resource "bucket" "assets" {
  service = "storage"
  name    = "shop-assets"
  public  = false
}`},
		Fields:  schema.Fields{"name": schema.String().Required(), "public": schema.Bool()},
		Outputs: schema.Fields{"url": schema.String()},
	}, sdk.Handlers{
		Create: mutate, Update: mutate, Delete: mutate,
		Export: func(ctx context.Context, r sdk.ExportRequest) (map[string]any, error) {
			var fields map[string]any
			err := store.View(ctx, func(st sdk.State) error {
				for _, b := range st.Bindings {
					if b.ProjectID == r.ProjectID && b.Address == r.Address && b.ResourceKey == r.ResourceKey {
						fields = b.Fields
						return nil
					}
				}
				return sdk.ErrConflict
			})
			return fields, err
		},
		Preflight: func(_ context.Context, r sdk.PreflightRequest) error { return nil },
		Rollback: map[sdk.Change]sdk.Compensator{sdk.Create: {
			Plan: func(_ context.Context, r sdk.CompensationRequest) (map[string]any, error) {
				return map[string]any{"effect": "delete"}, nil
			},
			Apply: func(_ context.Context, r sdk.CompensationRequest) (sdk.MutationResult, error) {
				return sdk.MutationResult{}, nil
			},
		}},
		Plan: func(_ context.Context, r sdk.PlanRequest) (sdk.Change, error) {
			if r.Fields["name"] == "" {
				return "", fmt.Errorf("empty name")
			}
			return sdk.Create, nil
		}})
	if err != nil {
		log.Fatal(err)
	}
	err = reg.RegisterData(schema.DataSource{Type: "region", Fields: schema.Fields{"name": schema.String().Required()}, Outputs: schema.Fields{"id": schema.String().Required()}}, func(_ context.Context, r sdk.DataRequest) (sdk.DataResult, error) {
		return sdk.DataResult{Values: map[string]any{"id": "region-" + r.Arguments["name"].(string)}, Revision: "1"}, nil
	})
	if err != nil {
		log.Fatal(err)
	}
	err = reg.RegisterFunction(schema.Function{Name: "normalize", Parameters: []schema.Parameter{{Name: "value", Field: schema.String()}}, Result: schema.String()}, func(_ context.Context, args []any) (any, error) {
		return strings.ToLower(strings.TrimSpace(args[0].(string))), nil
	})
	if err != nil {
		log.Fatal(err)
	}
	err = reg.RegisterAction(schema.Action{Type: "restart", Fields: schema.Fields{"target": schema.String().Required()}}, func(_ context.Context, r sdk.ActionRequest) error {
		// The demo records a simulated restart without controlling a real service.
		store.mu.Lock()
		defer store.mu.Unlock()
		f, err := os.OpenFile(*data+".actions", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(f, r.OperationID)
		ce := f.Close()
		if err != nil {
			return err
		}
		return ce
	})
	if err != nil {
		log.Fatal(err)
	}
	core, err := sdk.NewServer(sdk.Config{ServiceID: *serviceID, SchemaVersion: "1", Registry: &reg, Access: access{}, Store: store, StatusTTL: 24 * time.Hour, KeyTTL: 48 * time.Hour, MaxParallelism: 4})
	if err != nil {
		log.Fatal(err)
	}
	s, err := presentation.NewServer(core)
	if err != nil {
		log.Fatal(err)
	}

	l, err := net.Listen("unix", *path)
	if err != nil {
		log.Fatal(err)
	}
	if err = os.Chmod(*path, 0600); err != nil {
		l.Close()
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- s.Serve(l) }()
	select {
	case <-ctx.Done():
		timeout, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err = s.Stop(timeout); err != nil {
			log.Fatal(err)
		}
		err = <-done
	case err = <-done:
	}
	if err != nil {
		log.Fatal(err)
	}
}

func mutate(_ context.Context, m sdk.Mutation) (sdk.MutationResult, error) {
	if m.Change == sdk.Delete {
		return sdk.MutationResult{}, nil
	}
	name, _ := m.Desired["name"].(string)
	return sdk.MutationResult{Fields: m.Desired, Outputs: map[string]any{"url": "https://" + name + ".example.test"}, RollbackRef: m.OperationID}, nil
}

type fileStore struct {
	mu   sync.Mutex
	path string
}

func (f *fileStore) load() (sdk.State, error) {
	var s sdk.State
	b, err := os.ReadFile(f.path)
	if os.IsNotExist(err) {
		s.Init()
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err = json.Unmarshal(b, &s); err != nil {
		return s, err
	}
	s.Init()
	return s, nil
}
func (f *fileStore) View(ctx context.Context, fn func(sdk.State) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	s, err := f.load()
	if err != nil {
		return err
	}
	return fn(s)
}
func (f *fileStore) Update(ctx context.Context, fn func(*sdk.State) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	s, err := f.load()
	if err != nil {
		return err
	}
	if err = fn(&s); err != nil {
		return err
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(f.path), ".crico-state-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), f.path)
}
