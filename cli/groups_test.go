package cli

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGroupPlanningRespectsDependenciesAndLimits(t *testing.T) {
	r := Report{Schemas: map[string]Schema{"s": {AtomicGroupSize: 2, AtomicTypes: []string{"bucket"},
		Resources: map[string]Resource{"bucket": {Fields: map[string]Field{"name": {Type: "string"}}}}}},
		Steps: []Step{
			{Service: "s", Address: "bucket.a", Change: "create"},
			{Service: "s", Address: "bucket.b", Change: "create"},
			{Service: "s", Address: "bucket.c", Change: "create"},
			{Service: "s", Address: "bucket.d", Change: "update", WaitFor: []string{"bucket.a"}},
			{Service: "s", Address: "bucket.e", Change: "update", WaitFor: []string{"bucket.b"}},
			{Service: "s", Address: "bucket.f", Change: "replace"},
		}}
	planGroups(&r)
	require.Len(t, r.Groups, 1)
	require.Equal(t, []string{"bucket.a", "bucket.b"}, r.Groups[0].Addresses)
	r = Report{Schemas: map[string]Schema{"s": {AtomicGroupSize: 3, AtomicTypes: []string{"bucket"},
		Resources: map[string]Resource{"bucket": {Fields: map[string]Field{"secret": {Type: "string", Sensitive: true}}}}}},
		Steps: []Step{{Service: "s", Address: "bucket.a", Change: "create"}, {Service: "s", Address: "bucket.b", Change: "create"}}}
	planGroups(&r)
	require.Empty(t, r.Groups)
}
