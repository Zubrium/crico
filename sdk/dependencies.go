package sdk

import "sort"

func sameRefs(a, b []Ref) bool {
	if len(a) != len(b) {
		return false
	}
	x := append([]Ref(nil), a...)
	y := append([]Ref(nil), b...)
	less := func(v []Ref, i, j int) bool {
		if v[i].ServiceID == v[j].ServiceID {
			return v[i].ResourceKey < v[j].ResourceKey
		}
		return v[i].ServiceID < v[j].ServiceID
	}
	sort.Slice(x, func(i, j int) bool { return less(x, i, j) })
	sort.Slice(y, func(i, j int) bool { return less(y, i, j) })
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}
