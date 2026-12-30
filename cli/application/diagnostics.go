package cli

import (
	"context"
	"errors"
	"fmt"
	"sort"

	config "github.com/Zubrium/crico/cli/domain"
)

var ErrDrift = errors.New("resource drift detected")
var ErrIncomplete = errors.New("incomplete drift check")

type DriftReport struct {
	Version   string      `json:"version"`
	Project   string      `json:"project_id"`
	Complete  bool        `json:"complete"`
	Resources []DriftItem `json:"resources"`
	Errors    []string    `json:"errors"`
}
type DriftItem struct {
	Address   string   `json:"address"`
	ServiceID string   `json:"service_id"`
	State     string   `json:"state"`
	Changed   []string `json:"changed_paths"`
	Ignored   []string `json:"ignored_paths"`
}

func (e Engine) Drift(ctx context.Context) (DriftReport, error) {
	c, err := e.load()
	r := DriftReport{Version: "1", Project: c.Project, Complete: true, Resources: []DriftItem{}, Errors: []string{}}
	fail := func(message string) { r.Complete = false; r.Errors = append(r.Errors, message) }
	if err != nil {
		fail(err.Error())
		return r, ErrIncomplete
	}
	ignores := map[string]map[string]bool{}
	for _, res := range c.Resources {
		if res.Action {
			continue
		}
		k := res.Service + "\x00" + res.Type + "." + res.Name
		ignores[k] = map[string]bool{}
		for _, p := range res.Lifecycle.IgnoreChanges {
			ignores[k][p] = true
		}
	}
	var manifest config.Manifest
	if err = e.readYAML(e.Dir+"/crico.manifest.yaml", &manifest); err != nil || manifest.Project != c.Project || manifest.Version != "1" {
		fail("manifest missing or invalid")
	}
	ids := map[string]string{}
	for _, s := range manifest.Services {
		if _, exists := ids[s.Name]; exists {
			fail("duplicate manifest service")
		}
		ids[s.Name] = s.ID
	}
	if len(ids) != len(c.Services) {
		fail("manifest service set mismatch")
	}
	names := make([]string, 0, len(c.Services))
	for name := range c.Services {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		var s Schema
		if err = e.call(ctx, c, name, "discovery", map[string]any{"api_versions": []string{"1"}}, &s); err != nil || s.ID != ids[name] || s.API != "1" || s.Version != c.Services[name].Version {
			fail(name + ": discovery or identity mismatch")
			continue
		}
		items, err := e.inventory(ctx, c, name, s, c.Project)
		if err != nil {
			fail(name + ": incomplete inventory")
			continue
		}
		for _, b := range items {
			if b.Project != c.Project || b.Key == "" || b.Revision == "" {
				fail(name + ": invalid binding")
				continue
			}
			p := common(s, c.Project)
			p["resource_key"] = b.Key
			p["revision"] = b.Revision
			var d struct {
				State string   `json:"state"`
				Paths []string `json:"changed_paths"`
			}
			if err = e.call(ctx, c, name, "resources.drift", p, &d); err != nil {
				fail(name + ": drift unavailable for " + b.Address)
				continue
			}
			item := DriftItem{Address: b.Address, ServiceID: s.ID, State: d.State, Changed: []string{}, Ignored: []string{}}
			for _, path := range d.Paths {
				if ignores[name+"\x00"+b.Address][path] {
					item.Ignored = append(item.Ignored, path)
				} else {
					item.Changed = append(item.Changed, path)
				}
			}
			if d.State == "modified" && len(item.Changed) == 0 && len(item.Ignored) > 0 {
				item.State = "ignored"
			}
			if item.State != "unchanged" && item.State != "ignored" && item.State != "modified" && item.State != "missing" {
				fail(name + ": unknown drift state")
			}
			sort.Strings(item.Changed)
			sort.Strings(item.Ignored)
			r.Resources = append(r.Resources, item)
		}
	}
	sort.Slice(r.Resources, func(i, j int) bool {
		return r.Resources[i].ServiceID+r.Resources[i].Address < r.Resources[j].ServiceID+r.Resources[j].Address
	})
	if !r.Complete {
		return r, ErrIncomplete
	}
	for _, item := range r.Resources {
		if item.State == "modified" || item.State == "missing" {
			return r, ErrDrift
		}
	}
	return r, nil
}

type DeadLetter struct {
	Event struct {
		ID   string `json:"event_id"`
		Type string `json:"event_type"`
	} `json:"event"`
	Subscriber string `json:"subscriber_id"`
	Generation uint64 `json:"generation"`
	State      string `json:"state"`
	Attempts   int    `json:"attempts"`
}
type Operation struct {
	Phases         []OperationPhase `json:"phases,omitempty"`
	FailureDetails *ErrorDetails    `json:"failure_details,omitempty"`

	ID      string `json:"operation_id"`
	State   string `json:"state"`
	Failure string `json:"failure,omitempty"`
}

func (e Engine) service(ctx context.Context, name string) (config.Config, Schema, error) {
	c, r, err := e.discover(ctx)
	if err != nil {
		return c, Schema{}, err
	}
	if err = e.verifyManifest(r, false); err != nil {
		return c, Schema{}, err
	}
	s, ok := r.Schemas[name]
	if !ok {
		return c, s, fmt.Errorf("unknown service %s", name)
	}
	return c, s, nil
}
func (e Engine) DeadLetters(ctx context.Context, service, subscriber string) ([]DeadLetter, error) {
	c, s, err := e.service(ctx, service)
	if err != nil {
		return nil, err
	}
	if !s.Capabilities["events.dead_letters"] {
		return nil, errors.New("dead letter inspection unsupported")
	}
	p := common(s, c.Project)
	p["subscriber_id"] = subscriber
	return collectPages[DeadLetter](ctx, e, c, service, "events.dead_letters", p)
}
func (e Engine) Redrive(ctx context.Context, service, subscriber, event string, generation uint64, approved bool) (DeadLetter, error) {
	var d DeadLetter
	if !approved || subscriber == "" || event == "" || generation == 0 {
		return d, errors.New("explicit redrive approval and delivery identity required")
	}
	c, s, err := e.service(ctx, service)
	if err != nil {
		return d, err
	}
	if !s.Capabilities["events.redrive"] {
		return d, errors.New("redrive unsupported")
	}
	p := common(s, c.Project)
	p["subscriber_id"] = subscriber
	p["event_id"] = event
	p["generation"] = generation
	err = e.call(ctx, c, service, "events.redrive", p, &d)
	return d, err
}
func (e Engine) Cancel(ctx context.Context, service, operation string, approved bool) (Operation, error) {
	var op Operation
	if !approved || operation == "" {
		return op, errors.New("explicit cancellation approval and operation ID required")
	}
	c, s, err := e.service(ctx, service)
	if err != nil {
		return op, err
	}
	if !s.Capabilities["cancel"] {
		return op, errors.New("cancellation unsupported")
	}
	p := common(s, c.Project)
	p["operation_id"] = operation
	err = e.call(ctx, c, service, "operations.cancel", p, &op)
	return op, err
}
