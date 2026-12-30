package cli

import (
	"context"
	"errors"
	"fmt"
	"sort"
)

// DestroyPlan inventories every service in the Git manifest. Failure to contact
// any service or any protected binding blocks the entire plan.
func (e Engine) DestroyPlan(ctx context.Context) (Report, error) {
	c, r, err := e.discover(ctx)
	if err != nil {
		return r, err
	}
	r.Mode = "destroy"
	if err = e.verifyManifest(r, false); err != nil {
		return r, err
	}
	inventory := map[string]map[string]binding{}
	for name, s := range r.Schemas {
		if !s.Capabilities["apply"] {
			return r, fmt.Errorf("%s does not support apply", name)
		}
		items, err := e.inventory(ctx, c, name, s, r.Project)
		if err != nil {
			return r, err
		}
		seen := map[string]bool{}
		inventory[name] = map[string]binding{}
		if len(items) > 0 {
			r.FullDeletion = append(r.FullDeletion, name)
		}
		for _, b := range items {
			if b.Project != r.Project || b.Address == "" || b.Key == "" || b.Revision == "" || seen[b.Address] {
				return r, errors.New("invalid resource inventory")
			}
			seen[b.Address] = true
			inventory[name][b.Address] = b
			if b.Protected {
				return r, fmt.Errorf("resource protected: %s", b.Address)
			}
			p := common(s, r.Project)
			p["address"] = b.Address
			p["desired"] = map[string]any{"kind": "delete"}
			var result planned
			if err = e.call(ctx, c, name, "changes.plan", p, &result); err != nil {
				return r, err
			}
			if result.Change != "delete" || result.Key != b.Key || result.Revision == nil || *result.Revision != b.Revision {
				return r, errors.New("invalid delete plan")
			}
			r.Steps = append(r.Steps, Step{Service: name, Address: b.Address, Change: "delete", ResourceKey: b.Key, Revision: result.Revision})
		}
	}
	sort.Strings(r.FullDeletion)
	index, err := inventoryIndex(r, inventory)
	if err != nil {
		return r, err
	}
	if err = orderSteps(&r, index); err != nil {
		return r, err
	}
	planGroups(&r)
	if err := e.evaluatePolicies(ctx, c, &r); err != nil {
		return r, err
	}
	return r, nil
}
