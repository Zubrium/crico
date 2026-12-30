package sdk

// Product identifiers must not alias another binding or change during an
// in-place update. Identity problems after a product effect require reconciliation.
func validIdentity(st *State, p params, result MutationResult) bool {
	key := result.ResourceKey
	if key == "" {
		return true
	}
	if p.Change == Update && key != p.ResourceKey {
		return false
	}
	for _, b := range st.Bindings {
		if b.ResourceKey == key && (b.ProjectID != p.ProjectID || b.Address != p.Address) {
			return false
		}
	}
	return true
}
func applyIdentity(b *Binding, result MutationResult) {
	if result.ResourceKey != "" {
		b.ResourceKey = result.ResourceKey
	}
	if result.Revision != "" {
		b.Revision = result.Revision
	}
}
