package cli

import (
	"context"
	"fmt"
	config "github.com/Zubrium/crico/cli/domain"
	"sort"
	"strings"
)

type reference struct {
	ServiceID string `json:"service_id"`
	Key       string `json:"resource_key"`
}
type indexedBinding struct {
	Service   string
	ServiceID string
	Binding   binding
}

func inventoryIndex(r Report, items map[string]map[string]binding) (map[string]indexedBinding, error) {
	out := map[string]indexedBinding{}
	keys := map[reference]bool{}
	for name, bs := range items {
		for addr, b := range bs {
			ref := reference{r.Schemas[name].ID, b.Key}
			if _, ok := out[addr]; ok || keys[ref] {
				return nil, fmt.Errorf("duplicate managed binding: %s", addr)
			}
			keys[ref] = true
			out[addr] = indexedBinding{name, ref.ServiceID, b}
		}
	}
	return out, nil
}
func planRefs(deps []string, index map[string]indexedBinding) ([]reference, bool) {
	refs := []reference{}
	for _, d := range deps {
		if strings.HasPrefix(d, "data.") {
			continue
		}
		b, ok := index[d]
		if !ok {
			return nil, false
		}
		refs = append(refs, reference{b.ServiceID, b.Binding.Key})
	}
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].ServiceID == refs[j].ServiceID {
			return refs[i].Key < refs[j].Key
		}
		return refs[i].ServiceID < refs[j].ServiceID
	})
	return refs, true
}

// orderSteps preserves declared dependencies and reverses stored dependencies
// for deletion. A surviving consumer must first remove its old reference.
func orderSteps(r *Report, index map[string]indexedBinding) error {
	steps := map[string]Step{}
	for _, s := range r.Steps {
		if _, ok := steps[s.Address]; ok {
			return fmt.Errorf("duplicate step %s", s.Address)
		}
		steps[s.Address] = s
	}
	edges := map[string]map[string]bool{}
	for addr := range steps {
		edges[addr] = map[string]bool{}
	}
	for _, s := range steps {
		for _, d := range s.Dependencies {
			if _, ok := steps[d]; !ok {
				return fmt.Errorf("missing dependency %s for %s", d, s.Address)
			}
			edges[s.Address][d] = true
		}
	}
	byRef := map[reference]string{}
	for addr, b := range index {
		byRef[reference{b.ServiceID, b.Binding.Key}] = addr
	}
	// A moved binding retains its key and all references point to its new address.
	for _, s := range steps {
		if s.Change == "move" {
			if b, ok := index[s.From]; ok {
				byRef[reference{b.ServiceID, b.Binding.Key}] = s.Address
			}
		}
	}
	for addr, b := range index {
		consumer := addr
		for _, s := range steps {
			if s.Change == "move" && s.From == addr {
				consumer = s.Address
			}
		}
		for _, ref := range b.Binding.Dependencies {
			provider, ok := byRef[ref]
			if !ok {
				return fmt.Errorf("unknown stored dependency for %s", addr)
			}
			del, ok := steps[provider]
			if !ok || del.Change != "delete" {
				continue
			}
			cs, ok := steps[consumer]
			if !ok || cs.Change == "noop" {
				return fmt.Errorf("resource %s still depends on %s", consumer, provider)
			}
			if consumer != provider {
				edges[provider][consumer] = true
			}
		}
	}
	for addr, deps := range edges {
		step := steps[addr]
		for dep := range deps {
			step.WaitFor = append(step.WaitFor, dep)
		}
		sort.Strings(step.WaitFor)
		steps[addr] = step
	}
	ordered := []Step{}
	for len(steps) > 0 {
		ready := []string{}
		for a := range steps {
			if len(edges[a]) == 0 {
				ready = append(ready, a)
			}
		}
		if len(ready) == 0 {
			return fmt.Errorf("dependency cycle in plan")
		}
		sort.Strings(ready)
		for _, a := range ready {
			ordered = append(ordered, steps[a])
			delete(steps, a)
			delete(edges, a)
			for _, e := range edges {
				delete(e, a)
			}
		}
	}
	r.Steps = ordered
	return nil
}

func (e Engine) resolveRefs(ctx context.Context, c config.Config, j journal, deps []string) ([]reference, error) {
	refs := []reference{}
	for _, addr := range deps {
		if strings.HasPrefix(addr, "data.") {
			continue
		}
		var service string
		for _, s := range j.Plan.Steps {
			if s.Address == addr {
				service = s.Service
				break
			}
		}
		schema, ok := j.Plan.Schemas[service]
		if !ok || j.Keys[addr] == "" {
			return nil, fmt.Errorf("dependency not confirmed: %s", addr)
		}
		items, err := e.inventory(ctx, c, service, schema, j.Plan.Project)
		if err != nil {
			return nil, err
		}
		found := false
		for _, b := range items {
			if b.Address == addr && b.Project == j.Plan.Project && b.Key == j.Keys[addr] {
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("dependency binding changed: %s", addr)
		}
		refs = append(refs, reference{schema.ID, j.Keys[addr]})
	}
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].ServiceID == refs[j].ServiceID {
			return refs[i].Key < refs[j].Key
		}
		return refs[i].ServiceID < refs[j].ServiceID
	})
	return refs, nil
}

func checkMoveOwnership(index map[string]indexedBinding, from, to, service string) error {
	for _, addr := range []string{from, to} {
		if b, ok := index[addr]; ok && b.Service != service {
			return fmt.Errorf("move crosses services: %s to %s", from, to)
		}
	}
	return nil
}
