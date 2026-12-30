package sdk

// ErrorDetails is the safe, machine-readable portion of an RPC error.
type ErrorDetails struct {
	Code           string            `json:"code"`
	Category       string            `json:"category"`
	Retryable      bool              `json:"retryable"`
	Recommendation string            `json:"recommendation"`
	Context        map[string]string `json:"context,omitempty"`
}

func describeError(code, method, project, address string) ErrorDetails {
	d := ErrorDetails{Code: code, Category: "execution", Recommendation: "inspect_operation", Context: map[string]string{}}
	switch code {
	case "ACCESS_DENIED", "ACCESS_CHECK_FAILED":
		d.Category, d.Recommendation = "authorization", "check_permissions"
	case "REVISION_CONFLICT", "KEY_CONFLICT":
		d.Category, d.Recommendation = "conflict", "build_new_plan"
	case "SCHEMA_CHANGED", "INCOMPATIBLE_RPC", "METHOD_NOT_FOUND", "UNSUPPORTED":
		d.Category, d.Recommendation = "compatibility", "check_service_schema"
	case "INVALID_REQUEST", "INVALID_PARAMS", "PLAN_FAILED":
		d.Category, d.Recommendation = "validation", "check_configuration"
	case "OUTCOME_UNKNOWN":
		d.Category, d.Recommendation = "unknown", "reconcile_operation"
	}
	if method != "" {
		d.Context["method"] = method
	}
	if project != "" {
		d.Context["project_id"] = project
	}
	if address != "" {
		d.Context["address"] = address
	}
	return d
}
