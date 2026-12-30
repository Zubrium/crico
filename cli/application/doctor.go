package cli

import (
	"context"
	"fmt"
	"sort"

	config "github.com/Zubrium/crico/cli/domain"
)

type DoctorCheck struct {
	Service string `json:"service,omitempty"`
	Check   string `json:"check"`
	State   string `json:"state"`
	Reason  string `json:"reason,omitempty"`
}
type DoctorReport struct {
	Complete bool          `json:"complete"`
	Checks   []DoctorCheck `json:"checks"`
}

// Doctor checks each connection independently and never changes the manifest.
func (e Engine) Doctor(ctx context.Context) (Report, error) {
	c, err := e.loadConfig(e.Dir)
	check := &DoctorReport{Complete: true, Checks: []DoctorCheck{}}
	r := Report{Project: c.Project, Doctor: check, Schemas: map[string]Schema{}}
	add := func(service, name, state, reason string) {
		check.Checks = append(check.Checks, DoctorCheck{service, name, state, reason})
		if state != "passed" {
			check.Complete = false
		}
	}
	if err != nil {
		add("", "configuration", "failed", err.Error())
		return r, fmt.Errorf("invalid configuration")
	}
	if c.Settings.Services == nil {
		c.Settings.Services = map[string]config.Connection{}
	}
	add("", "configuration", "passed", "")
	var manifest config.Manifest
	manifestErr := e.readYAML(e.Dir+"/crico.manifest.yaml", &manifest)
	ids := map[string]string{}
	if manifestErr == nil && manifest.Version == "1" && manifest.Project == c.Project {
		for _, entry := range manifest.Services {
			if entry.Name == "" || entry.ID == "" || ids[entry.Name] != "" {
				manifestErr = fmt.Errorf("invalid manifest")
				break
			}
			ids[entry.Name] = entry.ID
		}
		if len(ids) != len(c.Services) {
			manifestErr = fmt.Errorf("service set mismatch")
		}
	} else {
		manifestErr = fmt.Errorf("invalid manifest")
	}
	if manifestErr != nil {
		add("", "manifest", "failed", "MANIFEST_MISMATCH")
	} else {
		add("", "manifest", "passed", "")
	}
	names := make([]string, 0, len(c.Services))
	for name := range c.Services {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		conn, err := e.connection(name, mergeConnection(c.Services[name].Connection, c.Settings.Services[name]))
		if err != nil {
			add(name, "connection", "failed", "INVALID_CONNECTION")
			add(name, "discovery", "unchecked", "CONNECTION_FAILED")
			continue
		}
		c.Settings.Services[name] = conn
		var s Schema
		if err = e.call(ctx, c, name, "discovery", map[string]any{"api_versions": []string{"1"}}, &s); err != nil {
			reason := "UNAVAILABLE"
			if d := DescribeError(err); d.Code != "CLIENT_ERROR" {
				reason = d.Code
			}
			add(name, "discovery", "failed", reason)
			add(name, "schema", "unchecked", "DISCOVERY_FAILED")
			continue
		}
		if s.API != "1" || s.ID == "" || s.MaxParallelism <= 0 || s.Resources == nil {
			add(name, "discovery", "failed", "INCOMPATIBLE_RPC")
			add(name, "schema", "unchecked", "DISCOVERY_FAILED")
			continue
		}
		if ids[name] != s.ID || conn.RecipientServiceID != "" && conn.RecipientServiceID != s.ID {
			add(name, "identity", "failed", "SERVICE_ID_MISMATCH")
		} else {
			add(name, "identity", "passed", "")
		}
		add(name, "discovery", "passed", "")
		if s.Version != c.Services[name].Version {
			add(name, "schema", "failed", "SCHEMA_CHANGED")
		} else {
			add(name, "schema", "passed", "")
			r.Schemas[name] = s
		}
	}
	if !check.Complete {
		return r, fmt.Errorf("incomplete project diagnostics")
	}
	return r, nil
}
