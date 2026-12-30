package domain

import "github.com/zclconf/go-cty/cty"

func SecretSource(v cty.Value) (SecretReference, bool) {
	var ref SecretReference
	if !v.IsMarked() {
		return ref, false
	}
	raw, marks := v.Unmark()
	if len(marks) != 1 || !raw.RawEquals(cty.StringVal("")) {
		return ref, false
	}
	for mark := range marks {
		var ok bool
		ref, ok = mark.(SecretReference)
		return ref, ok
	}
	return ref, false
}
