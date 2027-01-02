## Decision

An explicit authorization denial is a definitive rejection. An individual write also treats a revision precondition conflict as a rejection; group conflicts are reconciled per member. Other submission errors require a read of the original operation by idempotency key. A failed status read leaves the journal submitted for later reconciliation. Never resend a mutation to resolve uncertainty.

## Validation

Require an operation identity and a recognized state in status replies. Reject a changed identity when polling an existing operation. Validate journal states before using them in recovery.
