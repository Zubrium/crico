package cli

import (
	"context"
	"errors"

	"github.com/Zubrium/crico/cli/internal/transport"
)

type ErrorDetails struct {
	Code           string            `json:"code"`
	Category       string            `json:"category"`
	Retryable      bool              `json:"retryable"`
	Recommendation string            `json:"recommendation"`
	Context        map[string]string `json:"context,omitempty"`
}

// DescribeError preserves structured service errors for callers of the library.
func DescribeError(err error) ErrorDetails {
	d := ErrorDetails{Code: "CLIENT_ERROR", Category: "client", Recommendation: "inspect_diagnostics"}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		d.Code, d.Category, d.Recommendation = "REQUEST_CANCELLED", "transport", "check_operation"
		return d
	}
	var rpc *transport.RPCError
	if errors.As(err, &rpc) {
		d.Code = rpc.Code
		if rpc.Category != "" {
			d.Category = rpc.Category
		}
		if rpc.Recommendation != "" {
			d.Recommendation = rpc.Recommendation
		}
		d.Retryable, d.Context = rpc.Retryable, rpc.Context
	}
	return d
}
