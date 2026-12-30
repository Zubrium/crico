package sdk

import "github.com/Zubrium/crico/sdk/domain"

// ErrorDetails is the safe, machine-readable portion of an RPC error.
var describeError = domain.DescribeError

// decorateFailure adds safe structured context while retaining the v1 code.
func decorateFailure(op *Operation) {
	op.FailureDetails = nil
	if op.Failure == "" {
		return
	}
	d := describeError(op.Failure, "operations.status", op.ProjectID, op.Address)
	d.Context["operation_id"] = op.ID
	d.Context["run_id"] = op.RunID
	d.Context["step_id"] = op.StepID
	op.FailureDetails = &d
}
