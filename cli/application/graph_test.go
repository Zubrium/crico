package cli

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStoredDependenciesAndMoves(t *testing.T) {
	index := map[string]indexedBinding{
		"bucket.parent": {ServiceID: "s", Binding: binding{Key: "parent"}},
		"bucket.child":  {ServiceID: "s", Binding: binding{Key: "child", Dependencies: []reference{{ServiceID: "s", Key: "parent"}}}},
	}
	r := Report{Steps: []Step{{Address: "bucket.parent", Change: "delete"}, {Address: "bucket.child", Change: "delete"}}}
	require.NoError(t, orderSteps(&r, index))
	require.Equal(t, "bucket.child", r.Steps[0].Address)
	require.Equal(t, []string{"bucket.child"}, r.Steps[1].WaitFor)
	r = Report{Steps: []Step{{Address: "bucket.parent", Change: "delete"}, {Address: "bucket.child", Change: "noop"}}}
	require.Error(t, orderSteps(&r, index))
	r = Report{Steps: []Step{{Address: "bucket.renamed", Change: "move", From: "bucket.parent"},
		{Address: "bucket.child", Change: "noop", Dependencies: []string{"bucket.renamed"}}}}
	require.NoError(t, orderSteps(&r, index))
	refs, ok := planRefs([]string{"data.region.west", "bucket.parent", "bucket.child"}, index)
	require.True(t, ok)
	require.Equal(t, []reference{{"s", "child"}, {"s", "parent"}}, refs)
	_, ok = planRefs([]string{"bucket.missing"}, index)
	require.False(t, ok)
}

func TestGraphRejectsInvalidInventoryAndCycles(t *testing.T) {
	report := Report{Schemas: map[string]Schema{"s": {ID: "id"}, "alias": {ID: "id"}}}
	_, err := inventoryIndex(report, map[string]map[string]binding{
		"s": {"bucket.a": {Key: "key"}}, "alias": {"bucket.b": {Key: "key"}},
	})
	require.Error(t, err)
	for _, steps := range [][]Step{
		{{Address: "a"}, {Address: "a"}},
		{{Address: "a", Dependencies: []string{"missing"}}},
		{{Address: "a", Dependencies: []string{"b"}}, {Address: "b", Dependencies: []string{"a"}}},
	} {
		r := Report{Steps: steps}
		require.Error(t, orderSteps(&r, nil))
	}
	r := Report{Steps: []Step{{Address: "bucket.child", Change: "noop"}}}
	unknown := map[string]indexedBinding{"bucket.child": {Binding: binding{Dependencies: []reference{{"s", "missing"}}}}}
	require.Error(t, orderSteps(&r, unknown))
}
