package cli

import (
	"context"
	"errors"
)

var ErrPreflightIncomplete = errors.New("preflight incomplete")
var ErrPreflightFailed = errors.New("preflight failed")

type PreflightReport struct {
	Complete bool             `json:"complete"`
	Checks   []PreflightCheck `json:"checks"`
}
type PreflightCheck struct {
	Address string `json:"address"`
	State   string `json:"state"`
	Reason  string `json:"reason,omitempty"`
}

// Preflight rechecks a plan without reserving operations, acquiring leases,
// invoking mutations or consuming approvals. A later apply rechecks again.
func (e Engine) Preflight(ctx context.Context, plan Report) (PreflightReport, error) {
	out := PreflightReport{Complete: true, Checks: []PreflightCheck{}}
	fresh, err := e.replan(ctx, plan)
	if err != nil {
		out.Complete = false
		return out, err
	}
	if !sameJSON(plan, fresh) {
		out.Complete = false
		return out, errors.New("plan changed; build a new plan")
	}
	c, err := e.load()
	if err != nil {
		out.Complete = false
		return out, err
	}
	failed := false
	for _, step := range plan.Steps {
		check := PreflightCheck{Address: step.Address, State: "passed"}
		switch step.Change {
		case "noop", "read", "completed":
		case "create", "update", "delete", "replace":
			s := plan.Schemas[step.Service]
			typ := step.Address
			for i, ch := range typ {
				if ch == '.' {
					typ = typ[:i]
					break
				}
			}
			if !s.Resources[typ].Preflight {
				check.State, check.Reason = "unchecked", "UNSUPPORTED"
				break
			}
			p := common(s, plan.Project)
			inputs := map[string]any{}
			for k, v := range step.Desired {
				inputs[k] = v
			}
			sources := map[string]SecretRef{}
			for k, v := range step.Secrets {
				sources[k] = v.Source
			}
			values, _, err := e.bindSecrets(ctx, c, step.Service, s, plan.Schemas, plan.Project, step.Address, sources, step.Secrets)
			if err != nil {
				check.State, check.Reason = "failed", "SECRET_BINDING_CHANGED"
				break
			}
			for k, v := range values {
				inputs[k] = v
			}
			p["address"], p["change"], p["inputs"] = step.Address, step.Change, inputs
			p["resource_key"], p["expected_revision"] = step.ResourceKey, step.Revision
			p["prevent_destroy"], p["protect_set"] = step.PreventDestroy, step.ProtectSet
			if len(step.IgnoreChanges) > 0 {
				p["ignore_changes"] = step.IgnoreChanges
			}
			var reply struct {
				State  string `json:"state"`
				Reason string `json:"reason"`
			}
			if err := e.call(ctx, c, step.Service, "changes.preflight", p, &reply); err != nil {
				check.State, check.Reason = "failed", "CHECK_FAILED"
			} else if reply.State == "passed" || reply.State == "unchecked" || reply.State == "failed" {
				check.State, check.Reason = reply.State, reply.Reason
			} else {
				check.State, check.Reason = "failed", "INVALID_RESPONSE"
			}
		default:
			check.State, check.Reason = "unchecked", "DEPENDENT_OR_UNSUPPORTED"
		}
		if check.State != "passed" {
			out.Complete = false
		}
		if check.State == "failed" {
			failed = true
		}
		out.Checks = append(out.Checks, check)
	}
	for _, p := range plan.Policies {
		if p.Effect == "deny" {
			failed, out.Complete = true, false
			out.Checks = append(out.Checks, PreflightCheck{Address: p.ID, State: "failed", Reason: "POLICY_DENIED"})
		}
	}
	if failed {
		return out, ErrPreflightFailed
	}
	if !out.Complete {
		return out, ErrPreflightIncomplete
	}
	return out, nil
}
