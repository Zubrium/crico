package domain

import "github.com/zclconf/go-cty/cty"

func FileReference(v cty.Value) (FileSource, bool) {
	var ref FileSource
	if !v.IsMarked() {
		return ref, false
	}
	raw, marks := v.Unmark()
	if len(marks) != 1 || !raw.RawEquals(cty.StringVal("")) {
		return ref, false
	}
	for mark := range marks {
		var ok bool
		ref, ok = mark.(FileSource)
		return ref, ok
	}
	return ref, false
}
