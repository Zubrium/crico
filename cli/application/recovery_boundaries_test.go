package cli

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMoveMustStayWithinService(t *testing.T) {
	index := map[string]indexedBinding{"bucket.a": {Service: "a"}}
	require.Error(t, checkMoveOwnership(index, "bucket.a", "bucket.b", "b"))
	require.NoError(t, checkMoveOwnership(index, "bucket.a", "bucket.b", "a"))
	require.Error(t, checkMoveOwnership(index, "bucket.old", "bucket.a", "b"))
}

func TestReplacementOutcomePreservesPhases(t *testing.T) {
	var op operation
	require.NoError(t, json.Unmarshal([]byte(`{"operation_id":"op","state":"unknown","failure":"OUTCOME_UNKNOWN","failure_details":{"code":"OUTCOME_UNKNOWN"},"phases":[{"phase_id":"1","change":"create","resource_key":"key","state":"succeeded"},{"phase_id":"2","change":"delete","state":"failed"}]}`), &op))
	j := journal{Plan: Report{Steps: []Step{{Address: "bucket.a", Change: "replace"}}}, States: []string{"unknown"}}
	recordOutcome(&j, "bucket.a", op)
	step := runResult(j).Steps[0]
	require.Len(t, step.Phases, 2)
	require.Equal(t, "key", step.Phases[0].ResourceKey)
	require.Equal(t, "failed", step.Phases[1].State)
	require.Equal(t, "OUTCOME_UNKNOWN", step.FailureDetails.Code)
}

func TestAtomicConsumersWaitForAllMembers(t *testing.T) {
	r := Report{Schemas: map[string]Schema{"s": {AtomicGroupSize: 2, AtomicTypes: []string{"bucket"}}}, Steps: []Step{
		{Service: "s", Address: "bucket.a", Change: "create"},
		{Service: "s", Address: "bucket.b", Change: "create"},
		{Service: "s", Address: "bucket.c", Change: "create", WaitFor: []string{"bucket.a"}},
	}}
	planGroups(&r)
	require.Equal(t, []string{"bucket.a", "bucket.b"}, r.Steps[2].WaitFor)
}

func TestInvalidJournalStateIsNotSuccess(t *testing.T) {
	dir := t.TempDir()
	e := Engine{Adapters: testAdapters(), Dir: dir}
	j := journal{Plan: Report{Steps: []Step{{Address: "bucket.a"}}}, States: []string{"unexpected"}}
	_, err := e.execute(context.Background(), filepath.Join(dir, "journal.json"), j)
	require.ErrorContains(t, err, "invalid journal state")
}

func TestReverseCompensationDependencies(t *testing.T) {
	original := []Step{{Address: "bucket.a"}, {Address: "bucket.b", WaitFor: []string{"bucket.a"}}, {Address: "bucket.c", WaitFor: []string{"bucket.b"}}}
	undo := []Step{{Address: "bucket.c", Change: "blocked"}, {Address: "bucket.b", Change: "rollback"}, {Address: "bucket.a", Change: "rollback"}}
	linkCompensations([]Report{{Steps: original}}, undo)
	require.Equal(t, "blocked", undo[1].Change)
	require.Equal(t, "blocked", undo[2].Change)
	require.Equal(t, []string{"bucket.b"}, undo[2].WaitFor)
}
