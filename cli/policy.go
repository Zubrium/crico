package cli

import (
	"context"
	"fmt"
	"sort"

	"github.com/Zubrium/crico/cli/internal/config"
)

// Policy receives the complete selected scope without resource input values.
type Policy interface {
	Evaluate(context.Context, PolicyInput) (Decision, error)
}
type PolicyInput struct {
	ProjectID, Command string
	Steps              []PolicyStep
	PriorDeletions     int
}
type PolicyStep struct{ Service, Address, Change string }
type Decision struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Effect  string `json:"effect"`
	Reason  string `json:"reason"`
}

func (e Engine) evaluatePolicies(ctx context.Context, c config.Config, r *Report) error {
	in := PolicyInput{ProjectID: r.Project, Command: "apply", PriorDeletions: r.PriorDeletions}
	if r.Mode != "" {
		in.Command = r.Mode
	}
	deletions := 0
	for _, s := range r.Steps {
		in.Steps = append(in.Steps, PolicyStep{s.Service, s.Address, s.Change})
		if s.Change == "delete" || s.Change == "replace" || s.Change == "rollback" && s.SourceChange == "create" {
			deletions++
		}
	}
	seen := map[string]bool{}
	for _, p := range c.Policies {
		if p.Name == "" || seen[p.Name] {
			return fmt.Errorf("duplicate policy %s", p.Name)
		}
		seen[p.Name] = true
		d := Decision{ID: p.Name, Version: "1", Effect: "allow", Reason: "policy satisfied"}
		if p.PreventDestroy && deletions+r.PriorDeletions > 0 {
			d.Effect = "deny"
			d.Reason = "deletions forbidden"
		} else if p.MaxDeletions != nil && deletions+r.PriorDeletions > *p.MaxDeletions {
			d.Effect = "deny"
			d.Reason = "deletion limit exceeded"
		} else if p.RequireApproval {
			d.Effect = "require_approval"
			d.Reason = "explicit policy approval required"
		}
		r.Policies = append(r.Policies, d)
	}
	for _, p := range e.Policies {
		d, err := p.Evaluate(ctx, in)
		if err != nil {
			return fmt.Errorf("policy evaluation failed: %w", err)
		}
		if d.ID == "" || d.Version == "" || seen[d.ID] || d.Effect != "allow" && d.Effect != "deny" && d.Effect != "require_approval" {
			return fmt.Errorf("invalid policy decision")
		}
		seen[d.ID] = true
		r.Policies = append(r.Policies, d)
	}
	sort.Slice(r.Policies, func(i, j int) bool { return r.Policies[i].ID < r.Policies[j].ID })
	return nil
}
