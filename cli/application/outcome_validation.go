package cli

import (
	"errors"

	"github.com/Zubrium/crico/cli/domain"
)

// A denial is returned before admission. Other errors may describe an
// operation whose acknowledgement was lost, so they require a status read.
func submissionDenied(err error) (*ErrorDetails, bool) {
	var rpc *domain.RPCError
	if !errors.As(err, &rpc) || (rpc.Code != "DENIED" && rpc.Code != "ACCESS_DENIED") {
		return nil, false
	}
	detail := DescribeError(err)
	return &detail, true
}

// A revision precondition failure rejects the individual write. A group
// response is not classified this way because it may contain mixed outcomes.
func submissionRejected(err error) (*ErrorDetails, bool) {
	if detail, denied := submissionDenied(err); denied {
		return detail, true
	}
	var rpc *domain.RPCError
	if errors.As(err, &rpc) && rpc.Code == "REVISION_CONFLICT" {
		detail := DescribeError(err)
		return &detail, true
	}
	return nil, false
}

func validRemoteOperation(op operation) bool {
	if op.ID == "" {
		return false
	}
	switch op.State {
	case "running", "cancel_requested", "succeeded", "failed", "cancelled", "unknown":
		return true
	}
	return false
}

func validJournalStates(states []string) bool {
	for _, state := range states {
		switch state {
		case "pending", "submitted", "failed", "cancelled", "succeeded", "unknown", "blocked", "deferred":
		default:
			return false
		}
	}
	return true
}
