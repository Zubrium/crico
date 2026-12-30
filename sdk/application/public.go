package sdk

import (
	"context"
	"github.com/Zubrium/crico/sdk/domain/schema"
)

// Output values are obtained only through outputs.read, where the product can
// authorize the recipient. Inventory and status never carry output values.
func (s *Server) publicBinding(b Binding) Binding {
	b.Outputs = nil
	b.Fields = s.withoutSecrets(b.Address, b.Fields)
	b.Baseline = s.withoutSecrets(b.Address, b.Baseline)
	return b
}
func (s *Server) publicOperation(op Operation) Operation {
	decorateFailure(&op)
	op.AdoptKey = ""
	if op.Result != nil {
		b := s.publicBinding(*op.Result)
		op.Result = &b
	}
	return op
}
func (s *Server) checkAdoptBinding(ctx context.Context, p params) error {
	return s.store.View(ctx, func(st State) error {
		if _, ok := st.Bindings[bindingKey(p.ProjectID, p.Address)]; ok {
			return ErrConflict
		}
		for _, b := range st.Bindings {
			if b.ResourceKey == p.ResourceKey {
				return ErrConflict
			}
		}
		for _, op := range st.Operations {
			if op.AdoptKey == p.ResourceKey && (op.State == "running" || op.State == "cancel_requested" || op.State == "unknown") {
				return ErrConflict
			}
		}
		return nil
	})
}
func validOutputs(r schema.Resource, outputs map[string]any) bool {
	if (schema.Resource{Fields: r.Outputs}).Validate(outputs) != nil {
		return false
	}
	for name, v := range outputs {
		f, ok := r.Outputs[name]
		if !ok || f.Validate(v, name) != nil {
			return false
		}
	}
	return true
}
