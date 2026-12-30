package sdk

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"strconv"
)

// Store is implemented by the product. Update must serialize callbacks and commit
// all changes atomically, or discard them if the callback returns an error.
// State must survive process restarts. Callbacks must not call Store recursively.
type Store interface {
	View(context.Context, func(State) error) error
	Update(context.Context, func(*State) error) error
}

func id() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func bindingKey(project, address string) string { return project + "\x00" + address }
func nextRevision(rev string) string {
	n, _ := strconv.ParseUint(rev, 10, 64)
	return strconv.FormatUint(n+1, 10)
}

var (
	ErrConflict    = errors.New("REVISION_CONFLICT")
	ErrDenied      = errors.New("ACCESS_DENIED")
	ErrUnsupported = errors.New("UNSUPPORTED")
	ErrUnknown     = errors.New("OUTCOME_UNKNOWN")
)

// Mutate performs the product effect. An error must mean no effect was committed;
// use ErrUnknown for an ambiguous outcome. The product must reconcile by OperationID.
type MutationHandler func(context.Context, Mutation) (MutationResult, error)

func same(a, b any) bool        { return reflect.DeepEqual(a, b) }
func failure(code string) error { return fmt.Errorf("%s", code) }
