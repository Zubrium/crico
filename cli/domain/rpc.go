package domain

import (
	"time"
)

type Endpoint struct {
	Timeout                       time.Duration
	Socket, URL, Token, CAFile    string
	BasicUser, BasicPassword      string
	Headers                       map[string][]string
	ClientCertFile, ClientKeyFile string
}
type RPCError struct {
	Code           string
	Category       string
	Retryable      bool
	Recommendation string
	Context        map[string]string
}

func (e *RPCError) Error() string { return "RPC: " + e.Code }
