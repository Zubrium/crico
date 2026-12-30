package domain

import (
	"crypto/tls"
	"net/textproto"
)

type Params struct {
	UnknownPaths       []string          `json:"unknown_paths"`
	GroupID            string            `json:"group_id"`
	GroupItems         []Params          `json:"items"`
	FileSHA256         string            `json:"-"`
	FileSize           int64             `json:"-"`
	FileField          string            `json:"-"`
	SecretBindings     map[string]string `json:"secret_bindings"`
	Cursor             string            `json:"cursor"`
	FromVersion        string            `json:"from_version"`
	ToVersion          string            `json:"to_version"`
	Versions           []string          `json:"api_versions"`
	API                string            `json:"api_version"`
	ID                 string            `json:"service_id"`
	Schema             string            `json:"schema_version"`
	ProjectID          string            `json:"project_id"`
	Address            string            `json:"address"`
	RunID              string            `json:"run_id"`
	StepID             string            `json:"step_id"`
	Key                string            `json:"idempotency_key"`
	ResourceKey        string            `json:"resource_key"`
	Revision           *string           `json:"revision"`
	Expected           *string           `json:"expected_revision"`
	Change             Change            `json:"change"`
	Inputs             map[string]any    `json:"inputs"`
	Args               []any             `json:"args"`
	Type               string            `json:"type"`
	Arguments          map[string]any    `json:"arguments"`
	OperationID        string            `json:"operation_id"`
	SubscriberID       string            `json:"subscriber_id"`
	EventID            string            `json:"event_id"`
	Generation         uint64            `json:"generation"`
	RecipientServiceID string            `json:"recipient_service_id"`
	Dependencies       []Ref             `json:"dependencies"`
	IgnoreChanges      []string          `json:"ignore_changes"`
	PreventDestroy     bool              `json:"prevent_destroy"`
	ProtectSet         bool              `json:"protect_set"`
	From               string            `json:"from"`
	Name               string            `json:"name"`
	SourceRunID        string            `json:"source_run_id"`
	SourceOperationID  string            `json:"source_operation_id"`
	RollbackRef        string            `json:"rollback_ref"`
	SourceChange       Change            `json:"-"`
	Desired            struct {
		Kind   string         `json:"kind"`
		Fields map[string]any `json:"fields"`
		From   string         `json:"from"`
	} `json:"desired"`
}

// AccessRequest carries credentials supplied by the transport to the product.
type AccessRequest struct {
	DataType                                          string
	FileSHA256, FileField                             string
	FileSize                                          int64
	OutputName                                        string
	Method, ServiceID, ProjectID, Address             string
	RunID, StepID, OperationID, SubscriberID, EventID string
	RecipientServiceID, ResourceKey, IdempotencyKey   string
	Transport, RemoteAddr                             string
	Headers                                           Headers
	TLS                                               *tls.ConnectionState
	Change                                            Change
}
type Headers map[string][]string

func (h Headers) Get(key string) string { return textproto.MIMEHeader(h).Get(key) }

type RPCFailure struct {
	Number  int
	Details ErrorDetails
}
