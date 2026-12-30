package sdk

import (
	"errors"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// InputValidator is a pure check over normalized input fields. Paths declares
// the fields needed by this rule. An empty list requires the entire object.
// The check must never perform I/O or change its inputs.
type InputValidator struct {
	Paths []string
	Check func(map[string]any) bool
}

// ValidationError reports only schema paths, never the rejected values.
type ValidationError struct {
	Address string
	Paths   []string
}

func (e *ValidationError) Error() string { return "INVALID_PARAMS" }

func (h Handlers) validateRules(entry registration) error {
	for i, rule := range h.Validators {
		if rule.Check == nil {
			return errors.New("missing input validator")
		}
		for _, path := range rule.Paths {
			if _, ok := entry.resource.Fields[path]; !ok {
				return errors.New("unknown validator field: " + path)
			}
		}
		h.Validators[i].Paths = append([]string(nil), rule.Paths...)
	}
	return nil
}

// ValidateInputs runs the independent checks even when some inputs are
// deferred. Call with no deferred fields for full validation.
func (r *Registry) ValidateInputs(address string, fields map[string]any, deferred []string) error {
	typ, _, ok := strings.Cut(address, ".")
	entry, found := r.types[typ]
	if !ok || !found {
		return ErrUnsupported
	}
	unknown := map[string]bool{}
	for _, name := range deferred {
		if _, ok := entry.resource.Fields[name]; !ok {
			return ErrConflict
		}
		unknown[name] = true
	}
	if len(unknown) > 0 {
		partial := entry.resource
		partial.Fields = maps.Clone(partial.Fields)
		partial.Blocks = maps.Clone(partial.Blocks)
		for name := range unknown {
			if _, known := fields[name]; known {
				return ErrConflict
			}
			delete(partial.Fields, name)
			delete(partial.Blocks, name)
		}
		normalized, err := partial.Normalize(fields)
		if err != nil {
			return ErrConflict
		}
		fields = normalized
	} else {
		normalized, err := entry.resource.Normalize(fields)
		if err != nil {
			return ErrConflict
		}
		fields = normalized
	}
	return entry.checkInputs(address, fields, unknown)
}

func (entry registration) checkInputs(address string, fields map[string]any, deferred map[string]bool) error {
	invalid := map[string]bool{}
	failed := false
rules:
	for _, rule := range entry.handlers.Validators {
		if len(rule.Paths) == 0 && len(deferred) > 0 {
			continue
		}
		for _, name := range rule.Paths {
			if deferred[name] {
				continue rules
			}
		}
		if !runInputCheck(rule, fields) {
			failed = true
			for _, path := range rule.Paths {
				invalid[path] = true
			}
		}
	}
	if !failed {
		return nil
	}
	err := &ValidationError{Address: address}
	for name := range invalid {
		err.Paths = append(err.Paths, name)
	}
	sort.Strings(err.Paths)
	return err
}
func runInputCheck(rule InputValidator, fields map[string]any) (valid bool) {
	defer func() {
		if recover() != nil {
			valid = false
		}
	}()
	return rule.Check(maps.Clone(fields))
}

func (s *Server) validateInputs(p params) (any, error) {
	r := Registry{types: s.types}
	if err := r.ValidateInputs(p.Address, p.Inputs, p.UnknownPaths); err != nil {
		return nil, err
	}
	typ, _, _ := strings.Cut(p.Address, ".")
	deferred := []string{}
	for i, rule := range s.types[typ].handlers.Validators {
		for _, name := range p.UnknownPaths {
			if len(rule.Paths) == 0 || slices.Contains(rule.Paths, name) {
				deferred = append(deferred, strconv.Itoa(i))
				break
			}
		}
	}
	return map[string]any{"valid": true, "diagnostics": []string{}, "deferred_rules": deferred}, nil
}
