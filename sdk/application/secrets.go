package sdk

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"

	"github.com/Zubrium/crico/sdk/domain/schema"
)

// Secret bindings are scoped to one service, project, address and input.
// The product supplies a stable key and controls access to the binding method.
func (s *Server) secretBinding(project, address, field string, value any) (string, error) {
	if len(s.secretKey) < 32 {
		return "", ErrUnsupported
	}
	b, err := json.Marshal([]any{s.id, project, address, field, value})
	if err != nil {
		return "", ErrConflict
	}
	mac := hmac.New(sha256.New, s.secretKey)
	_, _ = mac.Write(b)
	return hex.EncodeToString(mac.Sum(nil)), nil
}

func (s *Server) bindSecrets(p params) (any, error) {
	typ, _, ok := strings.Cut(p.Address, ".")
	entry, found := s.types[typ]
	if !ok || !found || len(p.Inputs) == 0 {
		return nil, ErrConflict
	}
	bindings := map[string]string{}
	for name, value := range p.Inputs {
		f, exists := entry.resource.Fields[name]
		if !exists || !f.IsSensitive || f.Validate(value, name) != nil {
			return nil, ErrConflict
		}
		binding, err := s.secretBinding(p.ProjectID, p.Address, name, value)
		if err != nil {
			return nil, err
		}
		bindings[name] = binding
	}
	return map[string]any{"bindings": bindings}, nil
}

func safeFields(r schema.Resource, fields map[string]any) map[string]any {
	if fields == nil {
		return nil
	}
	out := make(map[string]any, len(fields))
	for k, v := range fields {
		if f, ok := r.Fields[k]; ok && !f.ContainsSensitive() {
			out[k] = v
		}
	}
	return out
}

func (s *Server) withoutSecrets(address string, fields map[string]any) map[string]any {
	typ, _, _ := strings.Cut(address, ".")
	return safeFields(s.types[typ].resource, fields)
}

func (s *Server) checkSecretBindings(address, project string, fields map[string]any, bindings map[string]string) error {
	typ, _, _ := strings.Cut(address, ".")
	for name, value := range fields {
		if !s.types[typ].resource.Fields[name].IsSensitive {
			continue
		}
		expected, err := s.secretBinding(project, address, name, value)
		if err != nil {
			return err
		}
		if !hmac.Equal([]byte(expected), []byte(bindings[name])) {
			return ErrConflict
		}
	}
	return nil
}
