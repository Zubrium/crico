package sdk

import "github.com/Zubrium/crico/sdk/domain"

type State = domain.State
type Binding = domain.Binding
type Ref = domain.Ref
type Operation = domain.Operation
type Lease = domain.Lease
type Delivery = domain.Delivery
type Pending = domain.Pending
type Mutation = domain.Mutation
type MutationResult = domain.MutationResult
type Phase = domain.Phase
type Change = domain.Change
type Event = domain.Event
type Upload = domain.Upload
type ErrorDetails = domain.ErrorDetails
type LeaseToken = domain.LeaseToken

const (
	Create        = domain.Create
	Noop          = domain.Noop
	Update        = domain.Update
	Delete        = domain.Delete
	Move          = domain.Move
	Replace       = domain.Replace
	Action        = domain.Action
	Rollback      = domain.Rollback
	BindingUpdate = domain.BindingUpdate
	Adopt         = domain.Adopt
)

type Reconciliation = domain.Reconciliation
type Reconciler = domain.Reconciler
